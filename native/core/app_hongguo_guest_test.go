package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/beilunyang/openhongguo/sdk"
	"github.com/beilunyang/openhongguo/sdk/model"
)

type guestFixture struct {
	details int
	plays   int
	wrong   bool
	failure error
}

func (f *guestFixture) GetSeriesBatch(_ context.Context, ids []string) ([]model.SeriesDetail, error) {
	f.details++
	series := &model.Series{}
	series.ID = ids[0]
	series.EpisodeCount = 36
	d := model.SeriesDetail{Series: series}
	for i := 1; i <= 36; i++ {
		d.Episodes = append(d.Episodes, model.Episode{ID: fmt.Sprint(100 + i), SeriesID: ids[0], Number: i, Playable: i != 9})
	}
	return []model.SeriesDetail{d}, nil
}

func (f *guestFixture) ResolvePlayback(_ context.Context, id string, opts sdk.PlaybackOptions) (*model.Playback, error) {
	f.plays++
	if opts.Channel != "v5" {
		return nil, errors.New("unexpected channel")
	}
	if f.failure != nil {
		return nil, f.failure
	}
	if f.wrong {
		id = "1000"
	}
	return &model.Playback{EpisodeID: id, Streams: []model.Stream{{URL: "https://example.org/" + id, Codec: "bytevc1", Width: 1080, Height: 1920}}}, nil
}

func TestHongguoGuestSeries(t *testing.T) {
	f := &guestFixture{}
	h := hongguoGuest{client: f}
	input := func(number int, video string) json.RawMessage {
		return json.RawMessage(fmt.Sprintf(`{"source":"hongguo","drama":{"source":"hongguo","sourceId":"123","id":"hongguo:123"},"index":%d,"chapter":{"id":"hongguo:123:%s","currentEpisode":%d,"videoId":"%s"}}`, number, video, number, video))
	}
	ctx := context.Background()
	got, err := h.read(ctx, "detail", input(0, ""))
	if err != nil || len(got.(map[string]any)["chapters"].([]guestChapter)) != 36 {
		t.Fatal("incomplete detail", err)
	}
	for _, number := range []int{3, 4, 13, 36} {
		video := fmt.Sprint(100 + number)
		old := video
		if number == 4 {
			old = "v1_abcdefghijklmnop"
		}
		got, err = h.read(ctx, "resolve", input(number, old))
		if err != nil || got.(subscriptionMedia).URL != "https://example.org/"+video {
			t.Fatal("episode", number, err)
		}
	}
	if f.details != 1 || f.plays != 4 {
		t.Fatal("unexpected call count")
	}
	for _, raw := range []json.RawMessage{input(4, "103"), input(9, "109"), input(37, "137"), input(1, "v1_short"), json.RawMessage(`{"source":"other"}`)} {
		if _, err = h.read(ctx, "resolve", raw); err == nil {
			t.Fatal("invalid or unavailable episode accepted")
		}
	}
	if f.plays != 4 {
		t.Fatal("unexpected playback request")
	}
	f.wrong = true
	if _, err = h.read(ctx, "resolve", input(4, "104")); err == nil {
		t.Fatal("mismatched response accepted")
	}
	for _, failure := range []error{sdk.ErrRateLimited, sdk.ErrAuthenticationRequired, sdk.ErrContentUnavailable, sdk.ErrDeviceRejected, sdk.ErrChallengeRequired} {
		f.failure = failure
		if _, err = h.read(ctx, "resolve", input(4, "104")); err == nil {
			t.Fatal("unexpected fallback", failure)
		}
	}
	f.failure = sdk.ErrTransport
	got, err = h.read(ctx, "resolve", input(4, "104"))
	if err != nil || !got.(map[string]bool)["fallback"] {
		t.Fatal("missing legacy fallback")
	}
}

func TestHongguoGuestPlan(t *testing.T) {
	pb := &model.Playback{ExpiresAt: time.Now().Unix() + 120, Streams: []model.Stream{
		{Codec: "bytevc2", Width: 1440, Height: 2560, URL: "https://example.org/ignored"},
		{Codec: "h264", Width: 720, Height: 1280, URL: "https://example.org/720", BackupURL: "https://example.org/720b"},
		{Codec: "bytevc1", Width: 1920, Height: 1080, URL: "https://example.org/1080", Protected: true},
		{Codec: "h264", Width: 360, Height: 640, URL: "https://example.org/video/public/preview"},
	}}
	p, ok := guestPlan(pb, "0123456789abcdef0123456789abcdef", 0)
	if !ok || p.Quality != 1080 || len(p.Variants) != 3 || len(p.Qualities) != 2 || p.ExpiresAt != pb.ExpiresAt*1000 || p.Key == "" {
		t.Fatal("wrong plan")
	}
	for _, quality := range []int{900, 720, 480} {
		p, ok = guestPlan(pb, "0123456789abcdef0123456789abcdef", quality)
		if !ok || p.URL != "https://example.org/720" || p.Key != "" {
			t.Fatal("quality selection failed")
		}
	}
	pb.ExpiresAt = time.Now().Unix() - 1
	if _, ok = guestPlan(pb, "", 0); ok {
		t.Fatal("expired stream accepted")
	}
}
