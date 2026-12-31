package control

import "testing"

func TestRoutePathFor(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{
		"/orders/o_1001":     "/orders/{id}",
		"/users/42/orders/7": "/users/{id}/orders/{id2}",
		"/files/550e8400-e29b-41d4-a716-446655440000": "/files/{id}",
		"/products/sku123": "/products/{id}",
		"/me/avatar":       "/me/avatar",
		"/v2/health":       "/v2/health",
		"/v2/orders/9":     "/v2/orders/{id}",
		"/":                "/",
	} {
		if got := routePathFor(in); got != want {
			t.Errorf("routePathFor(%q) = %q, want %q", in, got, want)
		}
	}
}
