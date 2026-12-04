package archtest

import (
	"go/ast"
	"go/types"
	"strings"
)

func (a *audit) mechanismRuntimeCalls() map[string]bool {
	graph := map[string][]string{}
	reached := map[string]bool{}
	providerMethods := map[string]bool{}
	for _, f := range a.files {
		if !f.production || a.layer(f.pkg.PkgPath) == -3 {
			continue
		}
		for _, decl := range f.ast.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && mechanismProviderMethod(f, fn) {
				providerMethods[strings.TrimPrefix(mechanismFunctionKey(f, fn), "*")] = true
			}
		}
	}
	for _, f := range a.files {
		if !f.production || a.layer(f.pkg.PkgPath) == -3 {
			continue
		}
		for _, decl := range f.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			key := mechanismFunctionKey(f, fn)
			name := strings.ToLower(fn.Name.Name)
			// ADR-19 permits Must helpers during bootstrap or a provider's
			// Boot. Keep those exact entrypoints out of the runtime roots;
			// a runtime caller still reaches them through the graph below.
			providerKey := strings.TrimPrefix(key, "*")
			boot := fn.Name.Name == "Boot" && (fn.Recv == nil && f.pkg.PkgPath == a.modulePath+"/bootstrap" ||
				fn.Recv != nil && providerMethods[providerKey] && providerMethods[strings.TrimSuffix(providerKey, ".Boot")+".Register"])
			for _, prefix := range []string{"boot", "handle", "run", "serve", "start", "dispatch", "process", "deliver"} {
				if strings.HasPrefix(name, prefix) && !boot {
					reached[key] = true
				}
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					callee := callName(f, call)
					if !strings.Contains(callee, ".") {
						callee = f.pkg.PkgPath + "." + callee
					}
					graph[key] = append(graph[key], callee)
				}
				return true
			})
		}
	}
	changed := true
	for changed {
		changed = false
		for from, targets := range graph {
			if !reached[from] {
				continue
			}
			for _, to := range targets {
				if !reached[to] {
					reached[to] = true
					changed = true
				}
			}
		}
	}
	return reached
}

// The same typed identity is used for declarations, calls and panic lookups.
// In particular, receiver methods must not share a package-level name or lose
// the edge from a runtime handler to a provider's Boot method.
func mechanismFunctionKey(f *sourceFile, fn *ast.FuncDecl) string {
	key := callName(f, &ast.CallExpr{Fun: fn.Name})
	if !strings.Contains(key, ".") {
		key = f.pkg.PkgPath + "." + key
	}
	return key
}

func mechanismProviderMethod(f *sourceFile, fn *ast.FuncDecl) bool {
	if fn.Recv == nil || (fn.Name.Name != "Boot" && fn.Name.Name != "Register") ||
		fn.Type.Params == nil || len(fn.Type.Params.List) != 1 ||
		fn.Type.Results != nil && len(fn.Type.Results.List) != 0 {
		return false
	}
	// A typed receiver identity is necessary to distinguish the provider from
	// unrelated methods in the same package. Without it, keep Boot a runtime
	// root rather than letting an unverified method suppress a panic finding.
	if f.pkg.TypesInfo == nil {
		return false
	}
	object, ok := f.pkg.TypesInfo.ObjectOf(fn.Name).(*types.Func)
	if !ok {
		return false
	}
	signature, ok := object.Type().(*types.Signature)
	if !ok || signature.Recv() == nil {
		return false
	}
	param := fn.Type.Params.List[0]
	if len(param.Names) > 1 {
		return false
	}
	const application = "github.com/goravel/framework/contracts/foundation.Application"
	if f.pkg.TypesInfo != nil {
		if typ := f.pkg.TypesInfo.TypeOf(param.Type); typ != nil && typeString(types.Unalias(typ)) == application {
			return true
		}
	}
	// Syntax-only fixtures retain the exact imported Application identity;
	// a similarly named local parameter type does not establish a provider.
	return callName(f, &ast.CallExpr{Fun: param.Type}) == application
}
