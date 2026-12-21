/*
Copyright 2026 The Kruise Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package gateway

import (
	"context"
	"testing"

	"github.com/openkruise/rollouts/api/v1beta1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"
	gatewayv1beta1 "sigs.k8s.io/gateway-api/apis/v1beta1"
)

func newTestRoute() *gatewayv1beta1.HTTPRoute {
	route := gatewayv1beta1.HTTPRoute(*routeDemo.DeepCopy())
	route.Name = "route"
	route.Namespace = "default"
	return &route
}

func newTestController(c client.Client) *gatewayController {
	name := "route"
	return &gatewayController{
		Client: c,
		conf: Config{
			Namespace:   "default",
			TrafficConf: &v1beta1.GatewayTrafficRouting{HTTPRouteName: &name},
		},
	}
}

func TestHTTPRouteV1(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = gatewayv1.AddToScheme(scheme)
	route := gatewayv1.HTTPRoute(*newTestRoute())
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(&route).Build()
	r := newTestController(c)
	if err := r.Initialize(context.TODO()); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if r.legacyVersion {
		t.Fatalf("v1 is served, legacyVersion must stay false")
	}
}

func TestHTTPRouteFallbackToV1beta1(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = gatewayv1.AddToScheme(scheme)
	_ = gatewayv1beta1.AddToScheme(scheme)
	// v1 HTTPRoute is "not served": every v1 call fails with a NoKindMatchError.
	noMatch := &meta.NoKindMatchError{GroupKind: schema.GroupKind{Group: "gateway.networking.k8s.io", Kind: "HTTPRoute"}, SearchedVersions: []string{"v1"}}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(newTestRoute()).WithInterceptorFuncs(interceptor.Funcs{
		Get: func(ctx context.Context, cl client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if _, ok := obj.(*gatewayv1.HTTPRoute); ok {
				return noMatch
			}
			return cl.Get(ctx, key, obj, opts...)
		},
		Update: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			if _, ok := obj.(*gatewayv1.HTTPRoute); ok {
				return noMatch
			}
			return cl.Update(ctx, obj, opts...)
		},
	}).Build()
	r := newTestController(c)
	if err := r.Initialize(context.TODO()); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if !r.legacyVersion {
		t.Fatalf("expected fallback to v1beta1")
	}
	strategy := &v1beta1.TrafficRoutingStrategy{Traffic: strPtr("20%")}
	r.conf.CanaryService = "canary"
	r.conf.StableService = "store-svc"
	if _, err := r.EnsureRoutes(context.TODO(), strategy); err != nil {
		t.Fatalf("EnsureRoutes: %v", err)
	}
	got := &gatewayv1beta1.HTTPRoute{}
	if err := c.Get(context.TODO(), types.NamespacedName{Namespace: "default", Name: "route"}, got); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, rule := range got.Spec.Rules {
		for _, ref := range rule.BackendRefs {
			if string(ref.Name) == "canary" {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("canary backend not written through v1beta1")
	}
}

func strPtr(s string) *string { return &s }
