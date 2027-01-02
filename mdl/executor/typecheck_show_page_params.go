// SPDX-License-Identifier: Apache-2.0

package executor

import (
	"strings"

	"github.com/mendixlabs/mxcli/mdl/ast"
	"github.com/mendixlabs/mxcli/mdl/exprcatalog"
	"github.com/mendixlabs/mxcli/mdl/exprcheck"
	"github.com/mendixlabs/mxcli/mdl/exprcheck/adapters"
)

// declareShowPageParams declares the primitive and enumeration parameters of
// every page a flow in the script shows, under adapters.ShowPageArgumentFlow,
// so a `show page` argument is checked like a call argument (ako/mxcli#3399).
// Object parameters are MDL119's, and are not declared. A page the script
// creates is read from the script; any other page from the project.
func declareShowPageParams(ctx *ExecContext, reader *exprcatalog.Reader, prog *ast.Program) {
	shown := map[string]bool{}
	scripted := map[string]bool{}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.CreatePageStmtV3:
			scripted[strings.ToLower(s.Name.String())] = true
			var params []exprcatalog.FlowParam
			for _, p := range s.Parameters {
				if fp, ok := scriptPageParamKind(reader, p); ok {
					params = append(params, fp)
				}
			}
			reader.DeclareFlow(adapters.ShowPageArgumentFlow(s.Name.String()), params)
		case *ast.CreateMicroflowStmt:
			collectShownPages(s.Body, shown)
		case *ast.CreateNanoflowStmt:
			collectShownPages(s.Body, shown)
		}
	}
	if ctx == nil || ctx.Backend == nil {
		return
	}
	unknown := false
	for qn := range shown {
		if !scripted[qn] {
			unknown = true
			break
		}
	}
	if !unknown {
		return
	}
	h, err := NewContainerHierarchyFromBackend(ctx.Backend)
	if err != nil || h == nil {
		return
	}
	pgs, err := ctx.Backend.ListPages()
	if err != nil {
		return
	}
	for _, p := range pgs {
		if p == nil {
			continue
		}
		mod := h.GetModuleName(h.FindModuleID(p.ContainerID))
		qn := mod + "." + p.Name
		key := strings.ToLower(qn)
		if mod == "" || scripted[key] || !shown[key] {
			continue
		}
		var params []exprcatalog.FlowParam
		for _, pp := range p.Parameters {
			if pp == nil || pp.EntityName != "" {
				continue
			}
			if pp.EnumerationName != "" {
				params = append(params, exprcatalog.FlowParam{Name: pp.Name, Kind: exprcheck.KindEnumeration, Ref: pp.EnumerationName})
				continue
			}
			if k, ok := storedPageParamKinds[pp.TypeName]; ok {
				params = append(params, exprcatalog.FlowParam{Name: pp.Name, Kind: k})
			}
		}
		reader.DeclareFlow(adapters.ShowPageArgumentFlow(qn), params)
	}
}

// storedPageParamKinds maps a stored page parameter's type to its kind.
var storedPageParamKinds = map[string]exprcheck.TypeKind{
	"DataTypes$StringType": exprcheck.KindString, "DataTypes$IntegerType": exprcheck.KindInteger,
	"DataTypes$LongType": exprcheck.KindLong, "DataTypes$DecimalType": exprcheck.KindDecimal,
	"DataTypes$BooleanType": exprcheck.KindBoolean, "DataTypes$DateTimeType": exprcheck.KindDateTime,
}

// scriptPageParamKind types a primitive or enumeration page parameter.
func scriptPageParamKind(reader *exprcatalog.Reader, p ast.PageParameter) (exprcatalog.FlowParam, bool) {
	if p.EntityType.Name != "" || p.Type.Kind == ast.TypeEntity || p.Type.Kind == ast.TypeListOf {
		return exprcatalog.FlowParam{}, false
	}
	fps := scriptFlowParams(reader, []ast.MicroflowParam{{Name: p.Name, Type: p.Type}})
	if len(fps) != 1 || fps[0].Kind == exprcheck.KindUnknown || fps[0].Kind == exprcheck.KindObject {
		return exprcatalog.FlowParam{}, false
	}
	return fps[0], true
}

func collectShownPages(body []ast.MicroflowStatement, into map[string]bool) {
	forEachMicroflowStatement(body, func(s ast.MicroflowStatement) {
		if sp, ok := s.(*ast.ShowPageStmt); ok && sp.PageName.Module != "" {
			into[strings.ToLower(sp.PageName.String())] = true
		}
	})
}
