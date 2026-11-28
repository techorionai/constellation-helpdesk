package queries_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/techorionai/constellation-helpdesk/internal/app/queries"
	apperrors "github.com/techorionai/constellation-helpdesk/internal/common/errors"
	"github.com/techorionai/constellation-helpdesk/internal/domain"
	"github.com/techorionai/constellation-helpdesk/internal/ports/customers"
	"github.com/techorionai/constellation-helpdesk/resources/test/mock"
)

func ptr[T any](v T) *T { return &v }

func make3() []domain.Customer {
	base := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	out := make([]domain.Customer, 0, 3)
	for i := 3; i >= 1; i-- {
		out = append(out, domain.Customer{
			ID: fmt.Sprintf("0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9e0%d", i), Name: "n", Email: "e@example.com",
			CreatedAt: base.Add(time.Duration(i) * time.Second), UpdatedAt: base,
		})
	}
	return out
}

func wantProblem(t *testing.T, err error, status int, code string) {
	t.Helper()
	pe, ok := apperrors.AsProblem(err)
	if !ok || pe.Status != status || pe.Code != code {
		t.Fatalf("error = %v, want %d %s", err, status, code)
	}
}

func TestListPagination(t *testing.T) {
	all := make3()
	repo := &mock.Customers{ListFunc: func(_ context.Context, after *customers.Cursor, limit int) ([]domain.Customer, error) {
		start := 0
		if after != nil {
			for i, c := range all {
				if c.ID == after.ID {
					start = i + 1
				}
			}
		}
		end := min(start+limit, len(all))
		return all[start:end], nil
	}}
	h := queries.NewListCustomers(repo)
	page1, err := h.Execute(context.Background(), queries.ListCustomers{PageSize: ptr(2)})
	if err != nil || len(page1.Items) != 2 || page1.NextPageToken == "" {
		t.Fatalf("page 1 = %+v, error = %v", page1, err)
	}
	page2, err := h.Execute(context.Background(), queries.ListCustomers{PageSize: ptr(2), PageToken: page1.NextPageToken})
	if err != nil || len(page2.Items) != 1 || page2.NextPageToken != "" || page2.Items[0].ID != all[2].ID {
		t.Fatalf("page 2 = %+v, error = %v", page2, err)
	}
	def, err := h.Execute(context.Background(), queries.ListCustomers{})
	if err != nil || len(def.Items) != 3 || def.NextPageToken != "" {
		t.Fatalf("default page = %+v, error = %v", def, err)
	}
}

func TestListLimitsAndTokens(t *testing.T) {
	repo := &mock.Customers{ListFunc: func(context.Context, *customers.Cursor, int) ([]domain.Customer, error) { return nil, nil }}
	h := queries.NewListCustomers(repo)
	for _, size := range []int{1, 200} {
		if _, err := h.Execute(context.Background(), queries.ListCustomers{PageSize: ptr(size)}); err != nil {
			t.Errorf("page size %d: %v", size, err)
		}
	}
	for _, size := range []int{0, 201, -1} {
		_, err := h.Execute(context.Background(), queries.ListCustomers{PageSize: ptr(size)})
		wantProblem(t, err, http.StatusBadRequest, "invalid_parameter")
	}

	all := make3()
	repo.ListFunc = func(context.Context, *customers.Cursor, int) ([]domain.Customer, error) { return all, nil }
	page, err := h.Execute(context.Background(), queries.ListCustomers{PageSize: ptr(2)})
	if err != nil {
		t.Fatal(err)
	}
	token := page.NextPageToken
	changed := []byte(token)
	changed[len(changed)/2] ^= 1
	// Raw encoding has no padding, so a padded token is not valid.
	for _, bad := range []string{
		string(changed), token[:len(token)-3], "!!!", "AAAA", strings.Repeat("a", queries.MaxPageTokenLength+1), token + "=",
	} {
		_, err := h.Execute(context.Background(), queries.ListCustomers{PageToken: bad})
		wantProblem(t, err, http.StatusBadRequest, "invalid_page_token")
	}
}

func TestListStoreUnavailable(t *testing.T) {
	repo := &mock.Customers{ListFunc: func(context.Context, *customers.Cursor, int) ([]domain.Customer, error) {
		return nil, fmt.Errorf("list: %w", customers.ErrUnavailable)
	}}
	_, err := queries.NewListCustomers(repo).Execute(context.Background(), queries.ListCustomers{})
	wantProblem(t, err, http.StatusServiceUnavailable, "unavailable")
	if pe, _ := apperrors.AsProblem(err); pe.RetryAfter != 5*time.Second {
		t.Fatalf("retry after = %s", pe.RetryAfter)
	}
}

func TestGetAndLookup(t *testing.T) {
	c := make3()[0]
	repo := &mock.Customers{
		GetFunc: func(_ context.Context, id string) (domain.Customer, error) {
			if id == c.ID {
				return c, nil
			}
			return domain.Customer{}, customers.ErrNotFound
		},
		FindByEmailFunc: func(_ context.Context, key string) (domain.Customer, error) {
			if key == "e@example.com" {
				return c, nil
			}
			return domain.Customer{}, customers.ErrNotFound
		},
	}
	get := queries.NewGetCustomer(repo)
	if got, err := get.Execute(context.Background(), queries.GetCustomer{ID: c.ID}); err != nil || got.ID != c.ID {
		t.Fatalf("get = %+v, %v", got, err)
	}
	_, err := get.Execute(context.Background(), queries.GetCustomer{ID: "0192f2c4-7b1e-7c3a-9d4e-5a6b7c8d9eff"})
	wantProblem(t, err, http.StatusNotFound, "customer_not_found")

	lookup := queries.NewLookupCustomer(repo)
	if got, err := lookup.Execute(context.Background(), queries.LookupCustomer{Email: "E@Example.COM"}); err != nil || got.ID != c.ID {
		t.Fatalf("lookup = %+v, %v", got, err)
	}
	_, err = lookup.Execute(context.Background(), queries.LookupCustomer{Email: "other@example.com"})
	wantProblem(t, err, http.StatusNotFound, "customer_not_found")
	for _, bad := range []string{"", "not-an-address", " e@example.com", `"A" <e@example.com>`, strings.Repeat("a", 255)} {
		_, err = lookup.Execute(context.Background(), queries.LookupCustomer{Email: bad})
		wantProblem(t, err, http.StatusBadRequest, "invalid_request")
		if pe, _ := apperrors.AsProblem(err); bad != "" && strings.Contains(pe.Detail, strings.TrimSpace(bad)) {
			t.Errorf("the problem has the value %.20q", bad)
		}
	}

	repo.GetFunc = func(context.Context, string) (domain.Customer, error) { return domain.Customer{}, errors.New("boom") }
	if _, err := get.Execute(context.Background(), queries.GetCustomer{ID: c.ID}); err == nil {
		t.Fatal("a store failure must give an error")
	} else if _, isProblem := apperrors.AsProblem(err); isProblem {
		t.Fatalf("a store failure is not a Problem: %v", err)
	}
}
