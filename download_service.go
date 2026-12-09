package mypod

import (
	"context"
	"fmt"
	"io"
	"io/ioutil"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/parkr/radar"
	"github.com/technoweenie/grohl"
)

type DownloadService struct {
	storageDir         string
	additionalYtdlArgs []string
}

func NewDownloadService(storageDir string, additionalYtdlArgs []string) DownloadService {
	// yt-dlp runs in a temporary directory, where a relative path would be wrong.
	if abs, err := filepath.Abs(storageDir); err == nil {
		storageDir = abs
	}
	return DownloadService{
		storageDir:         storageDir,
		additionalYtdlArgs: additionalYtdlArgs,
	}
}

// Create adds a RadarItem to the database.
func (ds DownloadService) Create(ctx context.Context, m radar.RadarItem) error {
	// Generate temporary dir to download in.
	tmpDir, err := os.MkdirTemp("", "mypod")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir) // clean up

	// Where the episode is copied before it appears in the feed: in storage, so
	// that publishing it is a rename. One per download, so they can't collide.
	ds.removeStaleStagingDirs()
	stagingDir, err := os.MkdirTemp(ds.storageDir, stagingPrefix)
	if err != nil {
		return err
	}
	defer removeStagingDir(stagingDir)

	// Gonna be really naughty and ignore the context... downloads take a long time.
	// Download URL into storage service and convert to M4A.
	dlCtx, cancel := context.WithTimeout(context.Background(), downloadTimeout)
	defer cancel()
	cmd := exec.CommandContext(dlCtx,
		"yt-dlp",
		ds.getCommandArgs(m.URL, stagingDir)...,
	)
	cmd.Dir = tmpDir
	// On timeout, stop the commands yt-dlp runs too, so none of them is still
	// writing to the staging dir once it's removed.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.Stderr = os.Stderr
	cmd.Stdout = os.Stdout
	grohl.Log(grohl.Data{
		"msg":  "starting download",
		"url":  m.URL,
		"dir":  tmpDir,
		"args": cmd.Args,
	})
	if err := cmd.Run(); err != nil {
		return err
	}

	grohl.Log(grohl.Data{
		"msg":            "completed download",
		"url":            m.URL,
		"dir":            tmpDir,
		"elapsed_user":   cmd.ProcessState.UserTime().String(),
		"elapsed_system": cmd.ProcessState.SystemTime().String(),
	})

	// Move thumbnail (and other files generated) to images dir
	fileInfos, err := ioutil.ReadDir(tmpDir)
	if err != nil {
		return err
	}
	for _, fileInfo := range fileInfos {
		if fileInfo.IsDir() {
			continue
		}

		grohl.Log(grohl.Data{
			"msg":  "moving thumbnail",
			"name": fileInfo.Name(),
		})
		err := MoveFile(
			filepath.Join(tmpDir, fileInfo.Name()),
			filepath.Join(ds.storageDir, "images", fileInfo.Name()),
		)
		if err != nil {
			return err
		}
	}

	grohl.Log(grohl.Data{
		"msg":            "completed download",
		"url":            m.URL,
		"dir":            tmpDir,
		"elapsed_user":   cmd.ProcessState.UserTime().String(),
		"elapsed_system": cmd.ProcessState.SystemTime().String(),
	})

	// Metadata?
	return err
}

// Shutdown closes the database connection.
func (ds DownloadService) Shutdown(ctx context.Context) {
}

const (
	// downloadTimeout is how long one download may take.
	downloadTimeout = 30 * time.Minute

	// stagingPrefix starts the name of each download's staging dir in storage.
	stagingPrefix = ".incoming-"

	// staleStagingAge is when a staging dir is assumed to be left over from a
	// crash: twice as long as any download can run.
	staleStagingAge = 2 * downloadTimeout
)

// removeStaleStagingDirs removes staging dirs that a crash or a failed cleanup
// left behind, with whatever partial files are in them.
func (ds DownloadService) removeStaleStagingDirs() {
	paths, _ := filepath.Glob(filepath.Join(ds.storageDir, stagingPrefix+"*"))
	for _, path := range paths {
		if info, err := os.Lstat(path); err == nil && time.Since(info.ModTime()) > staleStagingAge {
			removeStagingDir(path)
		}
	}
}

func removeStagingDir(path string) {
	if err := os.RemoveAll(path); err != nil {
		grohl.Log(grohl.Data{
			"msg":   "removing staging dir",
			"dir":   path,
			"error": err.Error(),
		})
	}
}

// publishCommand is the shell command that moves a finished episode into
// files/. Storage is often another filesystem, where mv is a slow copy, so it
// copies to stagingDir first. The second mv is then an instant rename, and
// the feed never lists a partial file.
func (ds DownloadService) publishCommand(stagingDir string) string {
	return fmt.Sprintf("touch {} && mv {} %q && mv %q/* %q",
		stagingDir, stagingDir, filepath.Join(ds.storageDir, "files"))
}

func (ds DownloadService) getCommandArgs(urlToDownload, stagingDir string) []string {
	args := []string{
		"--cookies", filepath.Join(ds.storageDir, "yt-dl-cookies.txt"),
		"--abort-on-error",      // tell me if something went wrong
		"--extract-audio",       // just audio
		"--audio-format", "m4a", // m4a format
		"--audio-quality", "0", // best audio quality
		"--add-metadata",    // add metadata to file
		"--embed-thumbnail", // add the thumbnail as cover art
		"--write-thumbnail", // write thumbnail to file as well
		"--embed-chapters",  // embed chapters into the output file
		"--exec", ds.publishCommand(stagingDir),
	}
	args = append(args, ds.additionalYtdlArgs...)
	args = append(args, urlToDownload)
	return args
}

// MoveFile provides os.Rename functionality within the Docker environment.
// See https://gist.github.com/var23rav/23ae5d0d4d830aff886c3c970b8f6c6b.
func MoveFile(sourcePath, destPath string) error {
	inputFile, err := os.Open(sourcePath)
	if err != nil {
		return fmt.Errorf("Couldn't open source file: %s", err)
	}
	outputFile, err := os.Create(destPath)
	if err != nil {
		inputFile.Close()
		return fmt.Errorf("Couldn't open dest file: %s", err)
	}
	defer outputFile.Close()
	_, err = io.Copy(outputFile, inputFile)
	inputFile.Close()
	if err != nil {
		return fmt.Errorf("Writing to output file failed: %s", err)
	}
	// The copy was successful, so now delete the original file
	err = os.Remove(sourcePath)
	if err != nil {
		return fmt.Errorf("Failed removing original file: %s", err)
	}
	return nil
}
