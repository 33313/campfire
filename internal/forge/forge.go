package forge

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	GitHub  = "github"
	Forgejo = "forgejo"
	GitLab  = "gitlab"
)

type kind struct {
	name   string
	hosted string
	root   string
	auth   string
	repos  string
	pulls  string
}

var kinds = map[string]kind{
	GitHub: {"GitHub", "https://github.com", "/api/v3", "Bearer ", "/user/repos?per_page=100",
		"/repos/%s/pulls?state=all&sort=updated&direction=desc&per_page=100"},
	Forgejo: {"Forgejo", "https://codeberg.org", "/api/v1", "token ", "/user/repos?limit=50",
		"/repos/%s/pulls?state=all&sort=recentupdate&limit=50"},
	GitLab: {"GitLab", "https://gitlab.com", "/api/v4", "Bearer ", "/projects?membership=true&simple=true&per_page=100",
		"/projects/%s/merge_requests?state=all&order_by=updated_at&sort=desc&per_page=100"},
}

func Hosted(k string) (string, bool) {
	kd, ok := kinds[k]
	return kd.hosted, ok
}

type Forge struct {
	Kind   string
	URL    string
	Token  string
	Secret string
}

func (f Forge) api() string {
	if f.Kind == GitHub && f.URL == kinds[GitHub].hosted {
		return "https://api.github.com"
	}
	return f.URL + kinds[f.Kind].root
}

type PullRequest struct {
	Remote    string
	Repo      string
	Number    int64
	Title     string
	URL       string
	State     string
	Author    string
	UpdatedAt time.Time
}

type Client struct {
	HTTP *http.Client
}

func New() *Client {
	return &Client{HTTP: &http.Client{Timeout: 30 * time.Second}}
}

func (c *Client) Account(ctx context.Context, f Forge) (string, error) {
	var out struct {
		Login    string `json:"login"`
		Username string `json:"username"`
	}
	if _, err := c.do(ctx, f, f.api()+"/user", &out); err != nil {
		return "", err
	}
	if out.Login == "" {
		return out.Username, nil
	}
	return out.Login, nil
}

var ErrUnchanged = errors.New("nothing has changed since the last read")

func Denied(err error) bool {
	var se *statusError
	return errors.As(err, &se) && (se.status == http.StatusForbidden || se.status == http.StatusNotFound)
}

func (c *Client) PullRequests(ctx context.Context, f Forge, r Repo, since time.Time, etag string) (out []PullRequest, tag string, err error) {
	next := f.api() + fmt.Sprintf(kinds[f.Kind].pulls, r.Key)
	if f.Kind == GitLab {
		next += "&updated_after=" + since.UTC().Format(time.RFC3339)
	}
	for first := true; next != ""; first = false {
		var page []PullRequest
		var got string
		if f.Kind == GitLab {
			var mrs []mrJSON
			next, _, err = c.get(ctx, f, next, "", &mrs)
			for _, m := range mrs {
				page = append(page, m.value(f, r.Name))
			}
		} else {
			var pulls []pullJSON
			next, got, err = c.get(ctx, f, next, etag, &pulls)
			for _, p := range pulls {
				page = append(page, p.value(f, r.Name))
			}
		}
		if err != nil {
			return nil, "", fmt.Errorf("%s: %w", r.Name, err)
		}
		if first {
			tag, etag = got, ""
		}
		for _, pr := range page {
			if pr.UpdatedAt.Before(since) {
				return out, tag, nil
			}
			out = append(out, pr)
		}
	}
	return out, tag, nil
}

type Repo struct{ Key, Name string }

func (c *Client) Repos(ctx context.Context, f Forge) ([]Repo, error) {
	next := f.api() + kinds[f.Kind].repos
	var out []Repo
	for next != "" {
		var page []struct {
			ID       int64  `json:"id"`
			FullName string `json:"full_name"`
			Path     string `json:"path_with_namespace"`
		}
		var err error
		if next, err = c.do(ctx, f, next, &page); err != nil {
			return nil, err
		}
		for _, r := range page {
			name := r.FullName + r.Path
			key := name
			if f.Kind == GitLab {
				key = strconv.FormatInt(r.ID, 10)
			}
			out = append(out, Repo{key, name})
		}
	}
	return out, nil
}

type pullJSON struct {
	ID        int64      `json:"id"`
	Number    int64      `json:"number"`
	Title     string     `json:"title"`
	HTMLURL   string     `json:"html_url"`
	State     string     `json:"state"`
	Draft     bool       `json:"draft"`
	Merged    bool       `json:"merged"`
	MergedAt  *time.Time `json:"merged_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
}

func (p pullJSON) value(f Forge, repo string) PullRequest {
	state := p.State
	switch {
	case p.Merged || p.MergedAt != nil:
		state = "merged"
	case state == "open" && p.Draft:
		state = "draft"
	}
	return PullRequest{Remote: remote(f, p.ID), Repo: repo, Number: p.Number, Title: p.Title,
		URL: p.HTMLURL, State: state, Author: p.User.Login, UpdatedAt: p.UpdatedAt}
}

type mrJSON struct {
	ID             int64     `json:"id"`
	IID            int64     `json:"iid"`
	Title          string    `json:"title"`
	WebURL         string    `json:"web_url"`
	State          string    `json:"state"`
	Draft          bool      `json:"draft"`
	WorkInProgress bool      `json:"work_in_progress"`
	UpdatedAt      time.Time `json:"updated_at"`
	Author         struct {
		Username string `json:"username"`
	} `json:"author"`
}

func (m mrJSON) value(f Forge, repo string) PullRequest {
	state := "closed"
	switch {
	case m.State == "merged":
		state = "merged"
	case m.State == "opened" && (m.Draft || m.WorkInProgress):
		state = "draft"
	case m.State == "opened":
		state = "open"
	}
	return PullRequest{Remote: remote(f, m.ID), Repo: repo, Number: m.IID, Title: m.Title,
		URL: m.WebURL, State: state, Author: m.Author.Username, UpdatedAt: m.UpdatedAt}
}

func remote(f Forge, id int64) string { return f.URL + "#" + strconv.FormatInt(id, 10) }

var ErrSignature = errors.New("the delivery's signature does not match")

type PullDelivery struct {
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	PullRequest *pullJSON `json:"pull_request"`
}

type MergeDelivery struct {
	Kind    string `json:"object_kind"`
	Project struct {
		ID   int64  `json:"id"`
		Path string `json:"path_with_namespace"`
	} `json:"project"`
	MR struct {
		IID int64 `json:"iid"`
	} `json:"object_attributes"`
}

func (c *Client) Delivery(ctx context.Context, f Forge, h http.Header, body []byte) (*PullRequest, error) {
	if !verify(f, h, body) {
		return nil, ErrSignature
	}
	if strings.HasPrefix(h.Get("Content-Type"), "application/x-www-form-urlencoded") {
		form, err := url.ParseQuery(string(body))
		if err != nil {
			return nil, err
		}
		body = []byte(form.Get("payload"))
	}

	if f.Kind == GitLab {
		var in MergeDelivery
		if err := json.Unmarshal(body, &in); err != nil {
			return nil, err
		}
		if in.Kind != "merge_request" {
			return nil, nil
		}
		var m mrJSON
		if _, err := c.do(ctx, f, fmt.Sprintf("%s/projects/%d/merge_requests/%d", f.api(), in.Project.ID, in.MR.IID), &m); err != nil {
			return nil, err
		}
		pr := m.value(f, in.Project.Path)
		return &pr, nil
	}

	if !strings.HasPrefix(first(h, "X-GitHub-Event", "X-Forgejo-Event", "X-Gitea-Event"), "pull_request") {
		return nil, nil
	}
	var in PullDelivery
	if err := json.Unmarshal(body, &in); err != nil {
		return nil, err
	}
	if in.PullRequest == nil || in.PullRequest.ID == 0 {
		return nil, nil
	}
	pr := in.PullRequest.value(f, in.Repository.FullName)
	return &pr, nil
}

func verify(f Forge, h http.Header, body []byte) bool {
	if f.Secret == "" {
		return false
	}
	if f.Kind == GitLab {
		return subtle.ConstantTimeCompare([]byte(h.Get("X-Gitlab-Token")), []byte(f.Secret)) == 1
	}
	mac := hmac.New(sha256.New, []byte(f.Secret))
	mac.Write(body)
	want := mac.Sum(nil)
	sig := h.Get("X-Hub-Signature-256")
	if sig == "" {
		sig = "sha256=" + first(h, "X-Forgejo-Signature", "X-Gitea-Signature")
	}
	got, err := hex.DecodeString(strings.TrimPrefix(sig, "sha256="))
	return err == nil && strings.HasPrefix(sig, "sha256=") && hmac.Equal(got, want)
}

func first(h http.Header, names ...string) string {
	for _, n := range names {
		if v := h.Get(n); v != "" {
			return v
		}
	}
	return ""
}

var identifier = regexp.MustCompile(`^[A-Za-z0-9]{0,7}[A-Za-z]-[1-9][0-9]*$`)

func Identifiers(title string) []string {
	words := strings.FieldsFunc(title, func(r rune) bool { return r == ' ' || r == '\t' || r == ',' })
	var out []string
	seen := map[string]bool{}
	take := func(w string) bool {
		w = strings.TrimRight(w, ":.")
		var found []string
		for _, part := range strings.Split(strings.ReplaceAll(w, "][", "] ["), " ") {
			part = strings.TrimSuffix(strings.TrimPrefix(part, "["), "]")
			part = strings.TrimSuffix(strings.TrimPrefix(part, "("), ")")
			if !identifier.MatchString(part) {
				return false
			}
			found = append(found, strings.ToUpper(part))
		}
		for _, id := range found {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
		return true
	}
	i := 0
	for i < len(words) && take(words[i]) {
		i++
	}
	for j := len(words) - 1; j >= i && take(words[j]); j-- {
	}
	return out
}

func (c *Client) do(ctx context.Context, f Forge, url string, out any) (string, error) {
	next, _, err := c.get(ctx, f, url, "", out)
	return next, err
}

func (c *Client) get(ctx context.Context, f Forge, url, etag string, out any) (next, tag string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Accept", "application/json")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	if f.Token != "" {
		req.Header.Set("Authorization", kinds[f.Kind].auth+f.Token)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return "", "", err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotModified && etag != "" {
		return "", etag, ErrUnchanged
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return "", "", err
	}
	if res.StatusCode >= 300 {
		var e struct {
			Message any    `json:"message"`
			Error   string `json:"error"`
		}
		json.Unmarshal(body, &e)
		msg := res.Status
		if s, ok := e.Message.(string); ok && s != "" {
			msg = s
		} else if e.Error != "" {
			msg = e.Error
		}
		status := res.StatusCode
		if res.Header.Get("X-RateLimit-Remaining") == "0" || res.Header.Get("Retry-After") != "" {
			status = http.StatusTooManyRequests
		}
		return "", "", &statusError{status, kinds[f.Kind].name + ": " + msg}
	}
	if err := json.NewDecoder(bytes.NewReader(body)).Decode(out); err != nil {
		return "", "", err
	}
	return nextPage(res.Header.Get("Link")), res.Header.Get("ETag"), nil
}

type statusError struct {
	status int
	msg    string
}

func (e *statusError) Error() string { return e.msg }

var linkNext = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

func nextPage(link string) string {
	if m := linkNext.FindStringSubmatch(link); m != nil {
		return m[1]
	}
	return ""
}
