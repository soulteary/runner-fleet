package githubcheck

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAPIResponseAndPaginationFailures(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusInternalServerError} {
		fakeAPI(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status); _, _ = fmt.Fprint(w, "{") })
		var out map[string]any
		if err := doJSON(context.Background(), http.DefaultClient, http.MethodGet, apiBase, tokenRef{}, &out); err == nil {
			t.Fatalf("malformed response %d accepted", status)
		}
		if status == http.StatusOK {
			if err := doJSON(context.Background(), http.DefaultClient, http.MethodGet, apiBase, tokenRef{}, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := doJSON(context.Background(), http.DefaultClient, http.MethodGet, ":invalid", tokenRef{}, nil); err == nil {
		t.Fatal("invalid URL accepted")
	}
	if _, err := runnersEndpoint("repo", "not-a-repository"); err == nil {
		t.Fatal("invalid repository endpoint accepted")
	}
	fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, runnersJSON(maxPages*apiPerPage+1, strings.Split(strings.Repeat("alpha,", apiPerPage), ",")[:apiPerPage]...))
	})
	list, err := listRunners(context.Background(), http.DefaultClient, tokenRef{}, "repo", "o/r")
	if err == nil || len(list) != maxPages*apiPerPage || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("pagination cap silently accepted: len=%d err=%v", len(list), err)
	}
	if !visibilityDue("repo", "bad timestamp", time.Now()) {
		t.Fatal("invalid timestamp suppressed visibility refresh")
	}
	resp := &http.Response{StatusCode: 403, Header: http.Header{"X-Ratelimit-Remaining": []string{"0"}, "X-Ratelimit-Reset": []string{fmt.Sprint(time.Now().Add(time.Minute).Unix())}}}
	if err := httpError(resp, tokenRef{}); err == nil || !strings.Contains(err.Error(), "resets in") {
		t.Fatalf("missing reset diagnostic: %v", err)
	}
	if !errors.Is(httpError(&http.Response{StatusCode: 404}, tokenRef{}), errNotFound) {
		t.Fatal("404 sentinel identity lost")
	}
}

func TestMalformedRepositorySkipsGitHubRequests(t *testing.T) {
	requests := fakeAPI(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadRequest) })
	const target = "missing-repository-name"
	public, err := repoVisibility(t.Context(), http.DefaultClient, tokenRef{}, target)
	if err == nil || public != nil {
		t.Fatalf("visibility of invalid target: public=%v err=%v", public, err)
	}
	runners, err := listRunners(t.Context(), http.DefaultClient, tokenRef{}, "repo", target)
	if err == nil || runners != nil {
		t.Fatalf("runners for invalid target: runners=%v err=%v", runners, err)
	}
	if len(*requests) != 0 {
		t.Fatalf("invalid target sent requests: %v", *requests)
	}
}
