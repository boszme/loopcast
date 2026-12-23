// Package starter offers ready-made clips. The list is built in; the videos are
// downloaded from a GitHub release when someone asks for one.
package starter

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// See docs/STARTER_PACK.md for how to add a clip.
//
//go:embed pack
var pack embed.FS

type Clip struct {
	ID          string `json:"id"` // also the name of its poster, pack/<id>.jpg
	Name        string `json:"name"`
	Description string `json:"description"`
	Bytes       int64  `json:"bytes"`
	SHA256      string `json:"sha256"`
	URL         string `json:"url"`
	Licence     string `json:"licence"`
	Credit      string `json:"credit"` // who made it, and where it is from
}

// Clips lists the pack. A test checks the built-in file, so it can't be broken.
func Clips() []Clip {
	clips, err := parse()
	if err != nil {
		panic(err)
	}
	return clips
}

func parse() ([]Clip, error) {
	b, err := pack.ReadFile("pack/pack.json")
	if err != nil {
		return nil, err
	}
	clips := []Clip{}
	return clips, json.Unmarshal(b, &clips)
}

func Poster(id string) ([]byte, error) { return pack.ReadFile("pack/" + id + ".jpg") }

// stall is how long a download may go without receiving anything.
var stall = time.Minute

// Download fetches a clip to path, and fails unless it is exactly the expected file.
func Download(ctx context.Context, client *http.Client, c Clip, path string, progress func(done float64)) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	timer := time.AfterFunc(stall, func() { cancel(errors.New("the download stalled")) })
	defer timer.Stop()

	err := func() error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
		if err != nil {
			return err
		}
		res, err := client.Do(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return fmt.Errorf("the download failed: %s", res.Status)
		}
		f, err := os.Create(path)
		if err != nil {
			return err
		}
		sum := sha256.New()
		var got int64
		count := writer(func(b []byte) {
			got += int64(len(b))
			timer.Reset(stall)
			progress(min(float64(got)/float64(c.Bytes), 1))
		})
		// One byte more than expected is enough to know that it's wrong.
		_, err = io.Copy(io.MultiWriter(f, sum, count), io.LimitReader(res.Body, c.Bytes+1))
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
		if got != c.Bytes || hex.EncodeToString(sum.Sum(nil)) != c.SHA256 {
			return errors.New("the downloaded file is damaged or not the expected one")
		}
		return nil
	}()
	if err != nil && ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return err
}

type writer func([]byte)

func (w writer) Write(b []byte) (int, error) { w(b); return len(b), nil }
