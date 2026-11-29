//go:build e2e

package checks

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"mime/multipart"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"golang.org/x/image/webp"

	"github.com/Izmno/groundwork-tests/harness/probe"
)

// ---- stack ----

// stack recreates the whole stack with env overrides. scale also starts
// thumb-worker-2 and thumb-worker-3. It waits for every service to be ready.
func stack(t *testing.T, scale bool, env map[string]map[string]string) {
	t.Helper()
	ctx := context.Background()
	downAll(ctx)
	if err := project.SetEnv(env); err != nil {
		t.Fatal(err)
	}
	args := []string{"up", "-d", "--build", "--remove-orphans"}
	urls := []string{uploadAdminURL, workerAdminURL}
	if scale {
		args = append([]string{"--profile", "scale"}, args...)
		urls = append(urls, "http://localhost:19092", "http://localhost:19093")
	}
	if _, err := project.Run(ctx, args...); err != nil {
		t.Fatal(err)
	}
	for _, u := range urls {
		if err := probe.WaitFor(ctx, u+"/readyz", 200, 120*time.Second); err != nil {
			t.Fatalf("%s not ready: %v", u, err)
		}
	}
}

// ---- images ----

var (
	imgOnce sync.Once
	goodJPG []byte
)

func goodImage() []byte {
	imgOnce.Do(func() {
		img := image.NewRGBA(image.Rect(0, 0, 800, 600))
		for y := 0; y < 600; y++ {
			for x := 0; x < 800; x++ {
				img.Set(x, y, color.RGBA{uint8(x), uint8(y), uint8(x + y), 255})
			}
		}
		var b bytes.Buffer
		_ = jpeg.Encode(&b, img, &jpeg.Options{Quality: 80})
		goodJPG = b.Bytes()
	})
	return goodJPG
}

// corruptJPEG has a valid JPEG header and a body the decoder rejects.
func corruptJPEG() []byte {
	return append([]byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0}, bytes.Repeat([]byte{0x5a}, 4096)...)
}

// panicJPEG has a valid JPEG header and the marker that makes the worker's
// decoder panic (fault injection on).
func panicJPEG() []byte {
	return append([]byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0}, []byte("GWT-POISON-PANIC")...)
}

// ---- uploads ----

type upload struct {
	At      time.Time
	Latency time.Duration
	Status int
	ID     string
	Err    string
}

var uploadClient = &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 128}}

func postImage(ctx context.Context, data []byte) upload {
	u := upload{At: time.Now()}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "image.jpg")
	_, _ = fw.Write(data)
	_ = mw.Close()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, uploadURL+"/images", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := uploadClient.Do(req)
	u.Latency = time.Since(u.At)
	if err != nil {
		u.Err = err.Error()
		return u
	}
	defer resp.Body.Close()
	u.Status = resp.StatusCode
	var out struct{ ID string }
	_ = json.NewDecoder(resp.Body).Decode(&out)
	u.ID = out.ID
	return u
}

// uploadMany posts n copies of data with up to par requests at once, at most
// rate per second (0 means as fast as possible).
func uploadMany(ctx context.Context, n, par, rate int, data []byte) []upload {
	out := make([]upload, n)
	sem := make(chan struct{}, par)
	var wg sync.WaitGroup
	start := time.Now()
	for i := range n {
		if rate > 0 {
			due := start.Add(time.Duration(i) * time.Second / time.Duration(rate))
			if d := time.Until(due); d > 0 {
				time.Sleep(d)
			}
		}
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-sem; wg.Done() }()
			out[i] = postImage(ctx, data)
		}()
	}
	wg.Wait()
	return out
}

func accepted(us []upload) []string {
	var ids []string
	for _, u := range us {
		if u.Status == http.StatusAccepted && u.ID != "" {
			ids = append(ids, u.ID)
		}
	}
	return ids
}

func statusCounts(us []upload) map[int]int {
	m := map[int]int{}
	for _, u := range us {
		m[u.Status]++
	}
	return m
}

// ---- database ----

func psql(ctx context.Context, q string) (string, error) {
	out, err := project.Run(ctx, "exec", "-T", "postgres", "psql", "-U", "thumbs", "-d", "thumbs", "-tAc", q)
	return strings.TrimSpace(out), err
}

type counts struct {
	Total, Pending, Processing, Ready, Failed, Duplicated int
}

func (c counts) String() string {
	return fmt.Sprintf("rows=%d ready=%d failed=%d pending=%d processing=%d processed-more-than-once=%d",
		c.Total, c.Ready, c.Failed, c.Pending, c.Processing, c.Duplicated)
}

func dbCounts(ctx context.Context) (counts, error) {
	out, err := psql(ctx, `SELECT count(*),
		count(*) FILTER (WHERE status='pending'), count(*) FILTER (WHERE status='processing'),
		count(*) FILTER (WHERE status='ready'), count(*) FILTER (WHERE status='failed'),
		count(*) FILTER (WHERE completions > 1) FROM images`)
	if err != nil {
		return counts{}, err
	}
	f := strings.Split(out, "|")
	if len(f) != 6 {
		return counts{}, fmt.Errorf("unexpected psql output %q", out)
	}
	n := make([]int, 6)
	for i := range f {
		n[i], _ = strconv.Atoi(f[i])
	}
	return counts{n[0], n[1], n[2], n[3], n[4], n[5]}, nil
}

// waitTerminal polls until every row is ready or failed, or timeout.
func waitTerminal(ctx context.Context, want int, timeout time.Duration) (counts, time.Duration, error) {
	start := time.Now()
	for {
		c, err := dbCounts(ctx)
		if err == nil && c.Total >= want && c.Ready+c.Failed == c.Total {
			return c, time.Since(start), nil
		}
		if time.Since(start) > timeout {
			if err == nil {
				err = fmt.Errorf("not terminal after %s", timeout)
			}
			return c, time.Since(start), err
		}
		time.Sleep(time.Second)
	}
}

// ---- metrics and NATS ----

func metrics(url string) (map[string]float64, error) {
	resp, err := http.Get(url + "/metrics")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	m := map[string]float64{}
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) == 2 {
			v, _ := strconv.ParseFloat(f[1], 64)
			m[f[0]] = v
		}
	}
	return m, sc.Err()
}

// waitMetric polls until pred holds for the metric or timeout.
func waitMetric(url, name string, pred func(float64) bool, timeout time.Duration) (float64, error) {
	deadline := time.Now().Add(timeout)
	var last float64
	for time.Now().Before(deadline) {
		if m, err := metrics(url); err == nil {
			last = m[name]
			if pred(last) {
				return last, nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return last, fmt.Errorf("%s stayed at %v for %s", name, last, timeout)
}

type jsz struct {
	AccountDetails []struct {
		StreamDetail []struct {
			Name  string `json:"name"`
			State struct {
				Messages int `json:"messages"`
			} `json:"state"`
			ConsumerDetail []struct {
				Name           string `json:"name"`
				NumAckPending  int    `json:"num_ack_pending"`
				NumRedelivered int    `json:"num_redelivered"`
				NumPending     int    `json:"num_pending"`
			} `json:"consumer_detail"`
		} `json:"stream_detail"`
	} `json:"account_details"`
}

type queueState struct {
	Stream, DLQ, AckPending, Redelivered, Pending int
}

func natsState() (queueState, error) {
	var q queueState
	resp, err := http.Get(natsMonURL + "/jsz?accounts=true&streams=true&consumers=true")
	if err != nil {
		return q, err
	}
	defer resp.Body.Close()
	var j jsz
	if err := json.NewDecoder(resp.Body).Decode(&j); err != nil {
		return q, err
	}
	for _, a := range j.AccountDetails {
		for _, s := range a.StreamDetail {
			switch s.Name {
			case "THUMBS":
				q.Stream = s.State.Messages
				for _, c := range s.ConsumerDetail {
					q.AckPending, q.Redelivered, q.Pending = c.NumAckPending, c.NumRedelivered, c.NumPending
				}
			case "THUMBS_DLQ":
				q.DLQ = s.State.Messages
			}
		}
	}
	return q, nil
}

// ---- object storage ----

// thumbsComplete checks that every ready image has three decodable WebP
// thumbnails of the right width, and counts objects that are not.
func thumbsComplete(ctx context.Context) (checked int, bad []string, err error) {
	c, err := minio.New(minioHost, &minio.Options{Creds: credentials.NewStaticV4(s3AccessKey, s3SecretKey, "")})
	if err != nil {
		return 0, nil, err
	}
	out, err := psql(ctx, `SELECT id FROM images WHERE status='ready'`)
	if err != nil {
		return 0, nil, err
	}
	for _, id := range strings.Fields(out) {
		for _, size := range []int{128, 512, 1024} {
			key := fmt.Sprintf("thumbs/%s/%d.webp", id, size)
			obj, err := c.GetObject(ctx, "thumbnailer", key, minio.GetObjectOptions{})
			if err != nil {
				bad = append(bad, key+": "+err.Error())
				continue
			}
			data, err := io.ReadAll(obj)
			obj.Close()
			if err != nil {
				bad = append(bad, key+": "+err.Error())
				continue
			}
			cfg, err := webp.DecodeConfig(bytes.NewReader(data))
			if err != nil || cfg.Width != size {
				bad = append(bad, fmt.Sprintf("%s: width %d err %v", key, cfg.Width, err))
			}
			checked++
		}
	}
	return checked, bad, nil
}

// ---- logs ----

func logLines(ctx context.Context, service, contains string, max int) []string {
	raw, _ := project.Logs(ctx, service)
	var out []string
	for _, l := range strings.Split(raw, "\n") {
		if strings.Contains(l, contains) {
			out = append(out, l)
			if len(out) >= max {
				break
			}
		}
	}
	return out
}

func countLines(ctx context.Context, service, contains string) int {
	raw, _ := project.Logs(ctx, service)
	return strings.Count(raw, contains)
}

func timeline(trans []probe.Transition, t0 time.Time) string {
	var b strings.Builder
	for _, tr := range trans {
		fmt.Fprintf(&b, "%s +%6s  %d %s\n", "readyz", tr.At.Sub(t0).Round(250*time.Millisecond), tr.Status, tr.Err)
	}
	return b.String()
}

func sortedKeys(m map[int]int) string {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%d:%d", k, m[k]))
	}
	return strings.Join(parts, " ")
}
