package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/beilunyang/openhongguo/adapters"
	"github.com/beilunyang/openhongguo/adapters/memstore"
	"github.com/beilunyang/openhongguo/sdk"
	"github.com/beilunyang/openhongguo/sdk/model"
)

type hongguoGuestAPI interface {
	GetSeriesBatch(context.Context, []string) ([]model.SeriesDetail, error)
	ResolvePlayback(context.Context, string, sdk.PlaybackOptions) (*model.Playback, error)
}

type hongguoGuest struct {
	mu      sync.Mutex
	client  hongguoGuestAPI
	recent  *model.SeriesDetail
	expires time.Time
}

type guestChapter struct {
	ID      string `json:"id"`
	VideoID string `json:"videoId"`
	Number  int    `json:"currentEpisode"`
	Title   string `json:"title"`
}

var guestNumber = regexp.MustCompile(`^[1-9][0-9]{0,29}$`)
var guestWebID = regexp.MustCompile(`^v1_[A-Za-z0-9_-]{16,128}$`)
var errGuestMismatch = errors.New("红果分集信息不匹配，请刷新详情")
var errGuestUnavailable = errors.New("红果未向访客提供该集")

func (h *hongguoGuest) series(ctx context.Context, id string, refresh bool) (hongguoGuestAPI, *model.SeriesDetail, error) {
	h.mu.Lock()
	if h.client == nil {
		client, err := adapters.NewClient("", sdk.Options{ProfileStore: memstore.New(), RetryAttempts: 1, DeviceResets: sdk.Int(0)})
		if err != nil {
			h.mu.Unlock()
			return nil, nil, err
		}
		h.client = client
	}
	client, recent, expires := h.client, h.recent, h.expires
	h.mu.Unlock()
	if !refresh && recent != nil && recent.Series.ID == id && time.Now().Before(expires) {
		return client, recent, nil
	}
	items, err := client.GetSeriesBatch(ctx, []string{id})
	if err != nil {
		return nil, nil, err
	}
	if len(items) != 1 || items[0].Series == nil || len(items[0].Episodes) == 0 {
		return nil, nil, sdk.ErrAnonymousLimited
	}
	d := &items[0]
	if d.Series.ID != id {
		return nil, nil, errGuestMismatch
	}
	if d.Series.PayType != model.PayFree || d.Series.AgeGate != 0 {
		return nil, nil, errGuestUnavailable
	}
	if d.Series.EpisodeCount > len(d.Episodes) {
		return nil, nil, sdk.ErrAnonymousLimited
	}
	sort.Slice(d.Episodes, func(i, j int) bool { return d.Episodes[i].Number < d.Episodes[j].Number })
	seen := map[string]bool{}
	for i, ep := range d.Episodes {
		if ep.SeriesID != id || !guestNumber.MatchString(ep.ID) || ep.Number != i+1 || seen[ep.ID] {
			return nil, nil, errGuestMismatch
		}
		seen[ep.ID] = true
	}
	h.mu.Lock()
	h.recent, h.expires = d, time.Now().Add(2*time.Minute)
	h.mu.Unlock()
	return client, d, nil
}

func guestDetail(drama nativeDrama, detail *model.SeriesDetail) map[string]any {
	series := detail.Series
	drama.Title = firstNonEmpty(series.Title, drama.Title)
	drama.Description = firstNonEmpty(series.Description, drama.Description)
	drama.Cover = firstNonEmpty(series.CoverURL, drama.Cover)
	drama.Category = firstNonEmpty(series.Category, drama.Category)
	drama.Episodes = len(detail.Episodes)
	if series.Heat > 0 {
		drama.Heat = strconv.FormatInt(series.Heat, 10)
	}
	if series.PlayCount > 0 {
		drama.Views = strconv.FormatInt(series.PlayCount, 10)
	}
	if series.Status == model.SeriesEnd {
		drama.ReleaseStatus = "finished"
	} else if series.Status == model.SeriesUpdating {
		drama.ReleaseStatus = "ongoing"
	}
	chapters := make([]guestChapter, 0, len(detail.Episodes))
	for _, ep := range detail.Episodes {
		chapters = append(chapters, guestChapter{ID: drama.ID + ":" + ep.ID, VideoID: ep.ID, Number: ep.Number, Title: fmt.Sprintf("第%d集", ep.Number)})
	}
	return map[string]any{"drama": drama, "chapters": chapters}
}

func guestEpisode(dramaID string, episodes []model.Episode, chapter guestChapter, index int) (string, error) {
	if index == 0 {
		index = chapter.Number
	}
	if index < 1 || index > len(episodes) || chapter.Number != 0 && chapter.Number != index {
		return "", errGuestMismatch
	}
	id := chapter.VideoID
	if chapter.ID != "" {
		prefix := dramaID + ":"
		if !strings.HasPrefix(chapter.ID, prefix) {
			return "", errGuestMismatch
		}
		if id == "" {
			id = strings.TrimPrefix(chapter.ID, prefix)
		}
		if chapter.ID != prefix+id {
			return "", errGuestMismatch
		}
	}
	ep := episodes[index-1]
	if ep.Number != index || id != ep.ID && !guestWebID.MatchString(id) {
		return "", errGuestMismatch
	}
	if !ep.Playable {
		return "", errGuestUnavailable
	}
	return ep.ID, nil
}

func guestFailure(ctx context.Context, err error) (any, error) {
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case errors.Is(err, errGuestMismatch):
		return nil, errGuestMismatch
	case errors.Is(err, sdk.ErrRateLimited):
		return nil, errors.New("红果请求过于频繁，请稍后再试")
	case errors.Is(err, errGuestUnavailable), errors.Is(err, sdk.ErrAuthenticationRequired), errors.Is(err, sdk.ErrChallengeRequired), errors.Is(err, sdk.ErrDeviceRejected), errors.Is(err, sdk.ErrSignatureRejected), errors.Is(err, sdk.ErrContentUnavailable):
		return nil, errGuestUnavailable
	}
	return map[string]bool{"fallback": true}, nil
}

func (h *hongguoGuest) read(parent context.Context, action string, payload json.RawMessage) (any, error) {
	var input struct {
		Source  string       `json:"source"`
		Drama   nativeDrama  `json:"drama"`
		Chapter guestChapter `json:"chapter"`
		Index   int          `json:"index"`
		Quality int          `json:"quality"`
	}
	if json.Unmarshal(payload, &input) != nil || input.Source != sourceHongguo || input.Drama.Source != sourceHongguo || !guestNumber.MatchString(input.Drama.SourceID) || input.Drama.ID != sourceHongguo+":"+input.Drama.SourceID {
		return nil, errGuestMismatch
	}
	if action != "detail" && action != "metadata" && action != "resolve" {
		return nil, errGuestMismatch
	}
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()
	client, detail, err := h.series(ctx, input.Drama.SourceID, action != "resolve")
	if err != nil {
		return guestFailure(parent, err)
	}
	if action != "resolve" {
		return guestDetail(input.Drama, detail), nil
	}
	id, err := guestEpisode(input.Drama.ID, detail.Episodes, input.Chapter, input.Index)
	if err != nil {
		return nil, err
	}
	pb, err := client.ResolvePlayback(ctx, id, sdk.PlaybackOptions{Channel: "v5"})
	if err != nil && !errors.Is(err, sdk.ErrDRMProtected) {
		return guestFailure(parent, err)
	}
	if pb == nil || pb.EpisodeID != id {
		return nil, errGuestMismatch
	}
	key := ""
	if pb.Protected {
		k, err := sdk.ContentKey(pb)
		if err != nil {
			return nil, errGuestUnavailable
		}
		key = k.Hex
	}
	plan, ok := guestPlan(pb, key, input.Quality)
	if !ok {
		return guestFailure(parent, sdk.ErrAnonymousLimited)
	}
	return plan, nil
}

func guestPlan(pb *model.Playback, key string, requested int) (subscriptionMedia, bool) {
	if pb.AudioURL != "" || pb.ExpiresAt > 0 && pb.ExpiresAt <= time.Now().Unix()+10 {
		return subscriptionMedia{}, false
	}
	var variants []subscriptionMedia
	seen := map[string]bool{}
	for _, stream := range pb.Streams {
		if stream.HLS || stream.Dash || stream.Protected && len(key) != 32 {
			continue
		}
		switch strings.ToLower(stream.Codec) {
		case "h264", "avc", "avc1", "avc3", "h265", "hevc", "h265_hvc1", "hvc1", "hev1", "bytevc1":
		default:
			continue
		}
		height := min(stream.Width, stream.Height)
		if height <= 0 {
			height, _ = strconv.Atoi(strings.TrimSuffix(stream.Definition, "p"))
		}
		if height <= 0 {
			continue
		}
		for _, addr := range []string{stream.URL, stream.BackupURL} {
			u, err := url.Parse(addr)
			if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Port() != "" && u.Port() != "443" || strings.Contains(strings.ToLower(u.Path), "/video/public/") || seen[addr] {
				continue
			}
			seen[addr] = true
			plan := nativePlan{URL: addr, Quality: height, Headers: map[string]string{"Referer": "https://novel.snssdk.com/"}}
			if stream.Protected {
				plan.Key = key
			}
			if pb.ExpiresAt > 0 {
				plan.ExpiresAt = pb.ExpiresAt * 1000
			}
			variants = append(variants, subscriptionMedia{Source: sourceHongguo, nativePlan: plan})
		}
	}
	if len(variants) == 0 {
		return subscriptionMedia{}, false
	}
	sort.SliceStable(variants, func(i, j int) bool { return variants[i].Quality > variants[j].Quality })
	if len(variants) > 16 {
		variants = variants[:16]
	}
	selected := 0
	var qualities []int
	for i, v := range variants {
		if i > 0 && v.Quality == variants[i-1].Quality {
			continue
		}
		qualities = append(qualities, v.Quality)
		if requested > 0 && variants[selected].Quality > requested {
			selected = i
		}
	}
	result := variants[selected]
	result.Qualities = qualities
	result.Variants = variants
	return result, true
}
