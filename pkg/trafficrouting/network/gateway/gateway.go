/*
Copyright 2022 The Kruise Authors.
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
	"fmt"
	"reflect"

	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/util/retry"
	"k8s.io/klog/v2"
	utilpointer "k8s.io/utils/pointer"
	"sigs.k8s.io/controller-runtime/pkg/client"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"
	gatewayv1beta1 "sigs.k8s.io/gateway-api/apis/v1beta1"

	"github.com/openkruise/rollouts/api/v1beta1"
	"github.com/openkruise/rollouts/pkg/trafficrouting/network"
	"github.com/openkruise/rollouts/pkg/util"
)

type Config struct {
	// only for log info
	Key           string
	Namespace     string
	CanaryService string
	StableService string
	TrafficConf   *v1beta1.GatewayTrafficRouting
}

type gatewayController struct {
	client.Client
	conf Config
	// legacyVersion is set when the cluster only serves the v1beta1 HTTPRoute API.
	legacyVersion bool
}

// NewGatewayTrafficRouting The Gateway API is a part of the SIG Network.
func NewGatewayTrafficRouting(client client.Client, conf Config) (network.NetworkProvider, error) {
	r := &gatewayController{
		Client: client,
		conf:   conf,
	}
	return r, nil
}

func (r *gatewayController) Initialize(ctx context.Context) error {
	_, err := r.getHTTPRoute(ctx)
	return err
}

// getHTTPRoute reads the configured HTTPRoute through the GA gateway.networking.k8s.io/v1 API.
// If the cluster does not serve v1 HTTPRoute (older Gateway API CRDs that only ship v1beta1),
// it falls back to reading the v1beta1 version, which has an identical schema.
func (r *gatewayController) getHTTPRoute(ctx context.Context) (*gatewayv1.HTTPRoute, error) {
	key := types.NamespacedName{Namespace: r.conf.Namespace, Name: *r.conf.TrafficConf.HTTPRouteName}
	route := &gatewayv1.HTTPRoute{}
	err := r.Get(ctx, key, route)
	if err == nil || !meta.IsNoMatchError(err) {
		return route, err
	}
	legacy := &gatewayv1beta1.HTTPRoute{}
	if err := r.Get(ctx, key, legacy); err != nil {
		return nil, err
	}
	r.legacyVersion = true
	return (*gatewayv1.HTTPRoute)(legacy), nil
}

// updateHTTPRoute writes the HTTPRoute back using the API version it was read with.
func (r *gatewayController) updateHTTPRoute(ctx context.Context, route *gatewayv1.HTTPRoute) error {
	if r.legacyVersion {
		return r.Update(ctx, (*gatewayv1beta1.HTTPRoute)(route))
	}
	return r.Update(ctx, route)
}

func (r *gatewayController) EnsureRoutes(ctx context.Context, strategy *v1beta1.TrafficRoutingStrategy) (bool, error) {
	var weight *int32
	if strategy.Traffic != nil {
		is := intstr.FromString(*strategy.Traffic)
		weightInt, err := intstr.GetScaledValueFromIntOrPercent(&is, 100, true)
		if err != nil {
			return false, fmt.Errorf("invalid traffic %q for %s: %w", *strategy.Traffic, r.conf.Key, err)
		}
		weight = utilpointer.Int32(int32(weightInt))
	}
	matches := strategy.Matches
	// headerModifier := strategy.RequestHeaderModifier
	httpRoute, err := r.getHTTPRoute(ctx)
	if err != nil {
		return false, err
	}
	// desired route
	desiredRule := r.buildDesiredHTTPRoute(httpRoute.Spec.Rules, weight, matches)
	if reflect.DeepEqual(httpRoute.Spec.Rules, desiredRule) {
		return true, nil
	}
	// set route
	if err = retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		routeClone, err := r.getHTTPRoute(ctx)
		if err != nil {
			klog.Errorf("error getting updated httpRoute(%s/%s) from client", httpRoute.Namespace, httpRoute.Name)
			return err
		}
		routeClone.Spec.Rules = desiredRule
		return r.updateHTTPRoute(ctx, routeClone)
	}); err != nil {
		klog.Errorf("update %s httpRoute(%s) failed: %s", r.conf.Key, httpRoute.Name, err.Error())
		return false, err
	}
	klog.Infof("%s set HTTPRoute(%s) desiredRule(%s) success", r.conf.Key, *r.conf.TrafficConf.HTTPRouteName, util.DumpJSON(desiredRule))
	return false, nil
}

func (r *gatewayController) Finalise(ctx context.Context) (bool, error) {
	httpRoute, err := r.getHTTPRoute(ctx)
	if err != nil {
		if errors.IsNotFound(err) {
			return false, nil
		}
		klog.Errorf("%s get HTTPRoute failed: %s", r.conf.Key, err.Error())
		return false, err
	}
	// desired rule
	desiredRule := r.buildDesiredHTTPRoute(httpRoute.Spec.Rules, utilpointer.Int32(-1), nil)
	if reflect.DeepEqual(httpRoute.Spec.Rules, desiredRule) {
		return false, nil
	}
	if err = retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		routeClone, err := r.getHTTPRoute(ctx)
		if err != nil {
			klog.Errorf("error getting updated httpRoute(%s/%s) from client", httpRoute.Namespace, httpRoute.Name)
			return err
		}
		routeClone.Spec.Rules = desiredRule
		return r.updateHTTPRoute(ctx, routeClone)
	}); err != nil {
		klog.Errorf("update %s httpRoute(%s) failed: %s", r.conf.Key, httpRoute.Name, err.Error())
		return false, err
	}
	klog.Infof("%s TrafficRouting Finalise success", r.conf.Key)
	return true, nil
}

func (r *gatewayController) buildDesiredHTTPRoute(rules []gatewayv1.HTTPRouteRule, weight *int32, matches []v1beta1.HttpRouteMatch) []gatewayv1.HTTPRouteRule {
	var desired []gatewayv1.HTTPRouteRule
	// Only when finalize method parameter weight=-1,
	// then we need to remove the canary route policy and restore to the original configuration
	if weight != nil && *weight == -1 {
		for i := range rules {
			rule := rules[i]
			filterOutServiceBackendRef(&rule, r.conf.CanaryService)
			_, stableRef := getServiceBackendRef(rule, r.conf.StableService)
			if stableRef != nil {
				stableRef.Weight = utilpointer.Int32(1)
				setServiceBackendRef(&rule, *stableRef)
			}
			if len(rule.BackendRefs) != 0 {
				desired = append(desired, rule)
			}
		}
		return desired
		// according to the Gateway API definition, weight and headers cannot be supported at the same time.
		// A/B Testing, according to headers. current only support one match
	} else if len(matches) > 0 {
		return r.buildCanaryHeaderHttpRoutes(rules, matches)
	}
	// canary release, according to percentage of traffic routing
	return r.buildCanaryWeightHttpRoutes(rules, weight)
}

func (r *gatewayController) buildCanaryHeaderHttpRoutes(rules []gatewayv1.HTTPRouteRule, matches []v1beta1.HttpRouteMatch) []gatewayv1.HTTPRouteRule {
	var desired []gatewayv1.HTTPRouteRule
	var canaries []gatewayv1.HTTPRouteRule
	pathMatches := util.FilterHttpRouteMatch(matches, func(match v1beta1.HttpRouteMatch) bool {
		return match.Path != nil
	})
	nonPathMatches := util.FilterHttpRouteMatch(matches, func(match v1beta1.HttpRouteMatch) bool {
		return match.Path == nil
	})
	for i := range rules {
		rule := rules[i]
		if _, canaryRef := getServiceBackendRef(rule, r.conf.CanaryService); canaryRef != nil {
			continue
		}
		desired = append(desired, rule)
		if _, stableRef := getServiceBackendRef(rule, r.conf.StableService); stableRef == nil {
			continue
		}
		// according to stable rule to create canary rule
		canaryRule := rule.DeepCopy()
		_, canaryRef := getServiceBackendRef(*canaryRule, r.conf.StableService)
		canaryRef.Name = gatewayv1.ObjectName(r.conf.CanaryService)
		canaryRule.BackendRefs = []gatewayv1.HTTPBackendRef{*canaryRef}
		// set canary headers in httpRoute
		var newMatches []gatewayv1.HTTPRouteMatch
		for _, pathMatch := range pathMatches {
			newMatches = append(newMatches, gatewayv1.HTTPRouteMatch{
				Path:        pathMatch.Path,
				Headers:     pathMatch.Headers,
				QueryParams: pathMatch.QueryParams,
			})
		}
		// reset pathMatches
		pathMatches = nil
		if len(nonPathMatches) == 0 && len(newMatches) == 0 {
			continue
		}
		for j := range canaryRule.Matches {
			canaryRuleMatch := &canaryRule.Matches[j]
			for k := range nonPathMatches {
				canaryRuleMatchBase := *canaryRuleMatch
				// Clone Headers/QueryParams to avoid mutating the original
				// rule's underlying arrays via append. Preserve nil-ness so
				// the result is byte-for-byte identical to the previous
				// implementation when there is nothing to extend.
				if canaryRuleMatch.Headers != nil {
					canaryRuleMatchBase.Headers = append([]gatewayv1.HTTPHeaderMatch{}, canaryRuleMatch.Headers...)
				}
				if canaryRuleMatch.QueryParams != nil {
					canaryRuleMatchBase.QueryParams = append([]gatewayv1.HTTPQueryParamMatch{}, canaryRuleMatch.QueryParams...)
				}
				if len(nonPathMatches[k].Headers) > 0 {
					canaryRuleMatchBase.Headers = append(canaryRuleMatchBase.Headers, nonPathMatches[k].Headers...)
				}
				if len(nonPathMatches[k].QueryParams) > 0 {
					canaryRuleMatchBase.QueryParams = append(canaryRuleMatchBase.QueryParams, nonPathMatches[k].QueryParams...)
				}
				newMatches = append(newMatches, canaryRuleMatchBase)
			}
		}
		canaryRule.Matches = newMatches
		canaries = append(canaries, *canaryRule)
	}
	desired = append(desired, canaries...)
	return desired
}

func (r *gatewayController) buildCanaryWeightHttpRoutes(rules []gatewayv1.HTTPRouteRule, weight *int32) []gatewayv1.HTTPRouteRule {
	var desired []gatewayv1.HTTPRouteRule
	for i := range rules {
		// DeepCopy the rule so subsequent in-place mutations of BackendRefs
		// (via setServiceBackendRef) cannot alias the input slice's
		// underlying array. Without this, the diff in EnsureRoutes would see
		// desired == current and skip the Update on every step beyond the
		// first.
		rule := *rules[i].DeepCopy()
		_, stableRef := getServiceBackendRef(rule, r.conf.StableService)
		if stableRef == nil {
			desired = append(desired, rule)
			continue
		}
		_, canaryRef := getServiceBackendRef(rule, r.conf.CanaryService)
		if canaryRef == nil {
			canaryRef = stableRef.DeepCopy()
			canaryRef.Name = gatewayv1.ObjectName(r.conf.CanaryService)
		}
		stableWeight, canaryWeight := generateCanaryWeight(*weight)
		stableRef.Weight = &stableWeight
		canaryRef.Weight = &canaryWeight
		setServiceBackendRef(&rule, *stableRef)
		setServiceBackendRef(&rule, *canaryRef)
		desired = append(desired, rule)
	}
	return desired
}

// canaryPercent[0,100]
func generateCanaryWeight(canaryPercent int32) (stableWeight int32, canaryWeight int32) {
	canaryWeight = canaryPercent
	stableWeight = 100 - canaryPercent
	return stableWeight, canaryWeight
}

// getServiceBackendRef returns the index and a copy of the BackendRef in rule
// that targets the named Service. Per the Gateway API spec,
// BackendObjectReference.Kind defaults to "Service" when nil, so refs without
// an explicit Kind are treated as Service references.
// Returns (-1, nil) when no matching ref is found.
func getServiceBackendRef(rule gatewayv1.HTTPRouteRule, serviceName string) (int, *gatewayv1.HTTPBackendRef) {
	for i := range rule.BackendRefs {
		ref := rule.BackendRefs[i]
		if (ref.Kind == nil || *ref.Kind == "Service") && string(ref.Name) == serviceName {
			return i, &ref
		}
	}
	return -1, nil
}

func setServiceBackendRef(rule *gatewayv1.HTTPRouteRule, ref gatewayv1.HTTPBackendRef) {
	// Per Gateway API spec, Kind defaults to "Service" when nil; only refuse
	// when an explicit Kind other than Service is set.
	if ref.Kind != nil && *ref.Kind != "Service" {
		return
	}
	index, currentRef := getServiceBackendRef(*rule, string(ref.Name))
	if currentRef == nil {
		rule.BackendRefs = append(rule.BackendRefs, ref)
		return
	}
	rule.BackendRefs[index] = ref
}

func filterOutServiceBackendRef(rule *gatewayv1.HTTPRouteRule, serviceName string) {
	index, ref := getServiceBackendRef(*rule, serviceName)
	if ref == nil {
		return
	}
	oldRefs := rule.BackendRefs
	rule.BackendRefs = []gatewayv1.HTTPBackendRef{}
	for i := range oldRefs {
		if i == index {
			continue
		}
		rule.BackendRefs = append(rule.BackendRefs, oldRefs[i])
	}
}
