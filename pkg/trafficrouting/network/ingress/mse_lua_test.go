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

package ingress

import (
	"encoding/json"
	"os"
	"testing"

	lua "github.com/yuin/gopher-lua"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/openkruise/rollouts/pkg/util/luamanager"
)

func runMseLua(t *testing.T, obj map[string]interface{}) map[string]string {
	t.Helper()
	script, err := os.ReadFile("../../../../lua_configuration/trafficrouting_ingress/mse.lua")
	if err != nil {
		t.Fatalf("read mse.lua: %v", err)
	}
	l, err := (&luamanager.LuaManager{}).RunLuaScript(&unstructured.Unstructured{Object: obj}, string(script))
	if err != nil {
		t.Fatalf("run mse.lua: %v", err)
	}
	ret := l.Get(-1)
	if ret.Type() != lua.LTTable {
		t.Fatalf("expected table, got %s", ret.Type())
	}
	b, err := luamanager.Encode(ret)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// An Ingress without any annotations must not make the script fail on a nil table.
func TestMseLuaNilAnnotations(t *testing.T) {
	out := runMseLua(t, map[string]interface{}{"weight": "20"})
	if out["nginx.ingress.kubernetes.io/canary"] != "true" || out["nginx.ingress.kubernetes.io/canary-weight"] != "20" {
		t.Fatalf("unexpected annotations: %v", out)
	}
}

func TestMseLuaKeepsExistingAnnotations(t *testing.T) {
	out := runMseLua(t, map[string]interface{}{
		"weight":      "20",
		"annotations": map[string]interface{}{"foo": "bar"},
	})
	if out["foo"] != "bar" || out["nginx.ingress.kubernetes.io/canary-weight"] != "20" {
		t.Fatalf("unexpected annotations: %v", out)
	}
}
