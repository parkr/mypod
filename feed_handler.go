package mypod

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/ioutil"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dhowden/tag"
	"github.com/gabriel-vasile/mimetype"
	"github.com/jbub/podcasts"
	"github.com/technoweenie/grohl"
)

func NewFeedHandler(dir string, logger *grohl.Context) http.Handler {
	return &FeedHandler{
		dir:       dir,
		logger:    logger,
		durations: newDurationCache(),
	}
}

type FeedHandler struct {
	dir       string
	logger    *grohl.Context
	durations *durationCache
}

func (h *FeedHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	feed, err := h.GetFeed()
	if err != nil {
		http.Error(w, "error generating feed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if err := feed.Write(w); err != nil {
		http.Error(w, "error writing feed: "+err.Error(), http.StatusInternalServerError)
		return
	}
}

func (h *FeedHandler) GetFeed() (*podcasts.Feed, error) {
	conf, err := ReadConfig(filepath.Join(h.dir, "podcast.json"))
	if err != nil {
		return nil, err
	}

	baseURL, err := url.Parse(conf.BaseURL)
	if err != nil {
		return nil, err
	}

	// initialize the podcast
	podcast := &podcasts.Podcast{
		Title:       conf.Title,
		Description: conf.Description,
		Language:    conf.Language,
		Link:        conf.Link,
		Copyright:   conf.Copyright,
	}

	// add items
	items, err := h.ReadPodcastEpisodes(conf)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		// Complete podcast episode and image URLs
		item.Enclosure.URL = publicURL(baseURL, "/files/"+item.Enclosure.URL)
		item.Image.Href = publicURL(baseURL, item.Image.Href)

		podcast.AddItem(item)
	}

	// build feed
	return podcast.Feed(
		podcasts.Author(conf.Author),
		podcasts.NewFeedURL(conf.BaseURL+"/feed.xml"),
		podcasts.Subtitle(conf.Subtitle),
		podcasts.Summary(conf.Summary),
		podcasts.Owner(conf.Owner.Name, conf.Owner.Email),
		podcasts.Image(publicURL(baseURL, conf.Image)),
		setCategories(conf),
		setExplicit(conf.Explicit),
	)
}

// publicURL is the URL of a path on this server. The base URL can have a path
// of its own, when a reverse proxy serves mypod under a prefix.
func publicURL(baseURL *url.URL, urlPath string) string {
	// Not baseURL.JoinPath, which expects an escaped path: these are file names.
	u := &url.URL{
		Scheme: baseURL.Scheme,
		Opaque: baseURL.Opaque,
		User:   baseURL.User,
		Host:   baseURL.Host,
		Path:   path.Join("/", baseURL.Path, urlPath),
	}
	return u.String()
}

func setCategories(conf Config) func(f *podcasts.Feed) error {
	return func(f *podcasts.Feed) error {
		f.Channel.Categories = []*podcasts.ItunesCategory{}
		for _, category := range conf.Categories {
			f.Channel.Categories = append(f.Channel.Categories, &podcasts.ItunesCategory{
				Text: category,
			})
		}
		return nil
	}
}

func setExplicit(explicit bool) func(f *podcasts.Feed) error {
	return func(f *podcasts.Feed) error {
		f.Channel.Explicit = explicitValue(explicit)
		return nil
	}
}

func explicitValue(explicit bool) string {
	if explicit {
		return podcasts.ValueYes
	}
	return "no"
}

func (h *FeedHandler) ReadPodcastEpisodes(conf Config) ([]*podcasts.Item, error) {
	imagePaths, err := listImagePaths(h.dir + "/images")
	if err != nil {
		grohl.Log(grohl.Data{
			"msg":   "listing thumbnail images",
			"error": err.Error(),
		})
	}

	items := []*podcasts.Item{}
	walkErr := filepath.Walk(h.dir+"/files", func(filePath string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() {
			return nil
		}

		fileLocation, err := filepath.Rel(filepath.Join(h.dir, "files"), filePath)
		if err != nil {
			return err
		}

		item := &podcasts.Item{
			Title:    titleize(fileLocation),
			PubDate:  podcasts.NewPubDate(info.ModTime()),
			GUID:     hash(filePath + info.ModTime().String()),
			Author:   conf.Author,
			Subtitle: "A subtitle for this episode",
			Summary:  &podcasts.ItunesSummary{Value: "A summary for this episode"},
			Enclosure: &podcasts.Enclosure{
				URL:    filepath.ToSlash(fileLocation),
				Length: strconv.FormatInt(info.Size(), 10),
			},
			Explicit: explicitValue(conf.Explicit),
		}

		if thumbnailPath := episodeThumbnailPath(imagePaths, filePath); thumbnailPath != "" {
			item.Image = &podcasts.ItunesImage{Href: thumbnailPath}
		} else {
			item.Image = &podcasts.ItunesImage{Href: conf.Image}
		}

		if mime, err := mimetype.DetectFile(filePath); err == nil {
			item.Enclosure.Type = mime.String()
		}

		if metadata, err := readMetadata(filePath); err == nil {
			if title := metadata.Title(); title != "" {
				item.Title = title
			}
			if author := metadata.Artist(); author != "" {
				item.Author = author
			}
			if comment := metadata.Comment(); comment != "" {
				item.Summary = &podcasts.ItunesSummary{Value: comment}
			}
		}

		if duration, err := h.durations.get(filePath, info); err == nil {
			item.Duration = podcasts.NewDuration(duration)
		}

		items = append(items, item)
		return nil
	})

	// Sort by pubDate DESC (newer first, older last).
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].PubDate.Time.After(items[j].PubDate.Time)
	})

	return items, walkErr
}

func titleize(fileLocation string) string {
	title := fileLocation
	// Give me the base name
	title = filepath.Base(title)
	// Remove extension
	title = title[0 : len(title)-len(filepath.Ext(title))]
	// Replace underscores with spaces
	title = strings.Replace(title, "_", " ", -1)
	// Capitalize
	title = strings.Title(title)
	return title
}

func hash(str string) string {
	sum := sha256.Sum256([]byte(str))
	return hex.EncodeToString(sum[:])
}

func listImagePaths(imagesDir string) ([]string, error) {
	infos, err := ioutil.ReadDir(imagesDir)
	if err != nil {
		return []string{}, err
	}
	thumbnails := []string{}
	for _, info := range infos {
		if !info.IsDir() {
			thumbnails = append(thumbnails, info.Name())
		}
	}
	return thumbnails, nil
}

// videoID matches the ID yt-dlp puts at the end of a file name: "Title [ID]",
// or "Title-ID" (always YouTube's 11 characters) in older versions.
var videoID = regexp.MustCompile(`( \[[\w-]{8,}\]|-[\w-]{11})$`)

// episodeThumbnailPath finds the episode's image: the one with the same name,
// or else one whose name differs only by a video ID on either side.
func episodeThumbnailPath(imagePaths []string, filePath string) string {
	episodeName := stem(filepath.Base(filePath))
	withoutID := ""

	for _, thumbnailFileName := range imagePaths {
		if !isImage(thumbnailFileName) {
			continue
		}
		thumbnailName := stem(thumbnailFileName)
		if thumbnailName == episodeName {
			return "/images/" + thumbnailFileName
		}
		if withoutID == "" && (thumbnailName == stripVideoID(episodeName) || stripVideoID(thumbnailName) == episodeName) {
			withoutID = "/images/" + thumbnailFileName
		}
	}

	return withoutID
}

func stem(fileName string) string {
	return strings.TrimSuffix(fileName, filepath.Ext(fileName))
}

func stripVideoID(name string) string {
	return videoID.ReplaceAllString(name, "")
}

func isImage(fileName string) bool {
	switch strings.ToLower(filepath.Ext(fileName)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif":
		return true
	}
	return false
}

func readMetadata(filePath string) (tag.Metadata, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	return tag.ReadFrom(f)
}

func readDuration(ctx context.Context, filePath string) (time.Duration, error) {
	var buf bytes.Buffer
	cmd := exec.CommandContext(ctx, "ffprobe", "-show_entries", "format=duration", "-of", "default=noprint_wrappers=1:nokey=1", "-i", filePath)
	cmd.Stdout = &buf
	cmd.Stderr = nil
	err := cmd.Run()
	if err != nil {
		return 0, err
	}
	return parseDuration(buf.String())
}

// parseDuration parses ffprobe's duration output: a number of seconds, such as
// "27.193469\n". The podcasts library formats it as H:MM:SS in the feed.
func parseDuration(output string) (time.Duration, error) {
	return time.ParseDuration(strings.TrimSpace(output) + "s")
}
