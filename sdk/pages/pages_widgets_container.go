// SPDX-License-Identifier: Apache-2.0

package pages

import (
	"strings"

	"github.com/mendixlabs/mxcli/model"
)

// Container Widgets

// LayoutGrid represents a layout grid container.
type LayoutGrid struct {
	BaseWidget
	Rows []*LayoutGridRow `json:"rows,omitempty"`
	// Width is Forms$LayoutGrid.Width, a pages ContainerWidth: "FullWidth"
	// (Studio Pro's default) or "FixedWidth". Empty writes the default. It was
	// hard-coded, so describe → exec turned a fixed-width grid into a full-width
	// one (ako/mxcli-ledger FINDINGS #170).
	Width string `json:"width,omitempty"`
}

// LayoutGridRow represents a row in a layout grid.
//
// A row is not a widget — it has no name — but it carries a Forms$Appearance
// (class, style, design properties) and its own alignment, exactly like one.
// Empty values mean Mendix's defaults: no appearance, alignments "None", and
// SpacingBetweenColumns true (NoSpacingBetweenColumns is its negation, so the
// zero value is the default).
type LayoutGridRow struct {
	model.BaseElement
	Columns                 []*LayoutGridColumn   `json:"columns,omitempty"`
	Class                   string                `json:"class,omitempty"`
	Style                   string                `json:"style,omitempty"`
	DynamicClasses          string                `json:"dynamicClasses,omitempty"`
	DesignProperties        []DesignPropertyValue `json:"designProperties,omitempty"`
	VerticalAlignment       string                `json:"verticalAlignment,omitempty"`   // "None" (default), "Start", "Center", "End"
	HorizontalAlignment     string                `json:"horizontalAlignment,omitempty"` // "None" (default), "Start", "Center", "End"
	NoSpacingBetweenColumns bool                  `json:"noSpacingBetweenColumns,omitempty"`
	// ConditionalVisibility is the row's own visibility condition
	// (Forms$LayoutGridRow.ConditionalVisibilitySettings); nil writes Studio
	// Pro's null (mendixlabs/mxcli#1461). A column has no such slot.
	ConditionalVisibility *ConditionalVisibilitySettings `json:"conditionalVisibility,omitempty"`
}

// LayoutGridColumn represents a column in a layout grid. Like a row it has an
// appearance and a vertical alignment; empty means Mendix's default.
type LayoutGridColumn struct {
	model.BaseElement
	Weight            int                   `json:"weight"`
	TabletWeight      int                   `json:"tabletWeight"`
	PhoneWeight       int                   `json:"phoneWeight"`
	Widgets           []Widget              `json:"widgets,omitempty"`
	Class             string                `json:"class,omitempty"`
	Style             string                `json:"style,omitempty"`
	DynamicClasses    string                `json:"dynamicClasses,omitempty"`
	DesignProperties  []DesignPropertyValue `json:"designProperties,omitempty"`
	VerticalAlignment string                `json:"verticalAlignment,omitempty"` // "None" (default), "Start", "Center", "End"
}

// Container represents a generic container widget.
type Container struct {
	BaseWidget
	Widgets       []Widget            `json:"widgets,omitempty"`
	RenderMode    ContainerRenderMode `json:"renderMode,omitempty"`
	OnClickAction ClientAction        `json:"onClickAction,omitempty"` // optional "On click" action (clickable container)
}

// ContainerRenderMode represents how a container is rendered.
type ContainerRenderMode string

const (
	ContainerRenderModeDiv ContainerRenderMode = "Div"
)

// ContainerRenderModes are the members of Forms$DivContainer.RenderMode — the
// HTML element the container renders as (modelsdk/gen/pages ContainerRenderMode).
var ContainerRenderModes = []ContainerRenderMode{
	"Div", "Section", "Article", "Header", "Footer", "Main", "Nav", "Aside", "Hgroup", "Address",
}

// CanonicalContainerRenderMode returns the stored spelling of a container's
// RenderMode, matched case-insensitively. A value outside the enumeration is
// not one Studio Pro can open, so callers refuse it rather than store it.
func CanonicalContainerRenderMode(s string) (ContainerRenderMode, bool) {
	for _, m := range ContainerRenderModes {
		if strings.EqualFold(s, string(m)) {
			return m, true
		}
	}
	return "", false
}

// GroupBox represents a group box container.
type GroupBox struct {
	BaseWidget
	Caption     *ClientTemplate `json:"captionTemplate,omitempty"`
	Collapsible string          `json:"collapsible"` // "No", "YesInitiallyCollapsed", "YesInitiallyExpanded"
	HeaderMode  string          `json:"headerMode"`  // "Div", "H1"-"H6"
	Widgets     []Widget        `json:"widgets,omitempty"`
}

// TabContainer represents a tab container.
type TabContainer struct {
	BaseWidget
	TabPages      []*TabPage `json:"tabPages,omitempty"`
	DefaultPageID model.ID   `json:"defaultPageId,omitempty"`
	// ActiveAttributePath / ActiveAttributeRefSteps / ActiveSourceVariable are
	// Forms$TabControl.ActivePageAttributeRef and ActivePageSourceVariable, the
	// attribute that holds the active tab (bound like a text box's
	// AttributeRef); empty writes none. ActiveOnChangeAction is
	// ActivePageOnChangeAction, run when the active tab changes; nil writes the
	// empty Forms$NoAction.
	ActiveAttributePath     string             `json:"activeAttributePath,omitempty"`
	ActiveAttributeRefSteps []AttributeRefStep `json:"activeAttributeRefSteps,omitempty"`
	ActiveSourceVariable    *WidgetVariable    `json:"activeSourceVariable,omitempty"`
	ActiveOnChangeAction    ClientAction       `json:"activeOnChangeAction,omitempty"`
}

// TabPage represents a page within a tab container.
type TabPage struct {
	model.BaseElement
	Name          string      `json:"name"`
	Caption       *model.Text `json:"caption,omitempty"`
	Widgets       []Widget    `json:"widgets,omitempty"`
	RefreshOnShow bool        `json:"refreshOnShow,omitempty"`
	// ConditionalVisibility is Forms$TabPage.ConditionalVisibilitySettings. A
	// tab page is not a widget (no BaseWidget, no Appearance), so it carries
	// its own (mendixlabs/mxcli#1465).
	ConditionalVisibility *ConditionalVisibilitySettings `json:"conditionalVisibility,omitempty"`
	// Badge is Forms$TabPage.Badge, the text template shown beside the caption
	// (a counter, say); nil writes none, as Studio Pro stores an unset one
	// (mendixlabs/mxcli#1644).
	Badge *ClientTemplate `json:"badge,omitempty"`
}

// GetName returns the tab page's name.
func (tp *TabPage) GetName() string {
	return tp.Name
}

// ScrollContainer represents a scrollable container.
//
// Its children live in five named region slots, not in one list: a layout's
// topbar is in Top, its navigation in Left, its page content in Center. Widgets
// is the flat form some older documents use and is kept for reading them.
type ScrollContainer struct {
	BaseWidget
	ScrollBehavior ScrollBehavior `json:"scrollBehavior"`
	// LayoutMode is how the regions share the frame (ako/mxcli#1703): in
	// Headline the top region runs the full width and the left region starts
	// under it; in Sidebar the left region runs the full height and the top
	// bar sits beside it. Empty leaves it unwritten, which Studio Pro reads as
	// DefaultScrollContainerLayoutMode.
	LayoutMode string                   `json:"layoutMode,omitempty"`
	Regions    []*ScrollContainerRegion `json:"regions,omitempty"`
	Widgets    []Widget                 `json:"widgets,omitempty"`
}

// ScrollContainerLayoutModes are the members of Forms$ScrollContainer.LayoutMode
// (generated/metamodel PagesLayoutMode), spelled as stored.
var ScrollContainerLayoutModes = []string{"Headline", "Sidebar"}

// DefaultScrollContainerLayoutMode is the mode Studio Pro stores on a scroll
// container that was never set, and fills in when the key is absent
// (modelsdk/canon's measured property defaults). describe leaves it unsaid.
const DefaultScrollContainerLayoutMode = "Headline"

// CanonicalScrollContainerLayoutMode returns the stored spelling of a scroll
// container's LayoutMode, matched case-insensitively. Shared by the CREATE
// LAYOUT builder and the ALTER mutator, so the two accept the same values.
func CanonicalScrollContainerLayoutMode(s string) (string, bool) {
	return canonicalMember(s, ScrollContainerLayoutModes...)
}

// ScrollContainerRegion is one of a ScrollContainer's five slots.
//
// Slot is the position, not a free name: the region has no Name of its own in
// the BSON, so which slot it occupies is its identity. The BSON key for the
// centre slot is "CenterRegion" while the other four are bare positions —
// ScrollContainerSlot spells the MDL names and the codec maps them.
type ScrollContainerRegion struct {
	model.BaseElement
	Slot     ScrollContainerSlot `json:"slot"`
	Size     int                 `json:"size,omitempty"`
	SizeMode string              `json:"sizeMode,omitempty"`
	// ToggleMode is how a sidebar toggle button opens and closes the region:
	// None, PushContentAside, SlideOverContent, ShrinkContentInitiallyOpen or
	// ShrinkContentInitiallyClosed. Empty writes None. A layout with a toggle
	// and no toggleable region is CE0628 (mendixlabs/mxcli#1220).
	ToggleMode string   `json:"toggleMode,omitempty"`
	Class      string   `json:"class,omitempty"`
	Widgets    []Widget `json:"widgets,omitempty"`
}

// ScrollContainerSlot names one of the five regions.
type ScrollContainerSlot string

const (
	ScrollSlotTop    ScrollContainerSlot = "top"
	ScrollSlotRight  ScrollContainerSlot = "right"
	ScrollSlotBottom ScrollContainerSlot = "bottom"
	ScrollSlotLeft   ScrollContainerSlot = "left"
	ScrollSlotCenter ScrollContainerSlot = "center"
)

// ScrollBehavior represents how scrolling behaves.
type ScrollBehavior string

const (
	ScrollBehaviorVertical   ScrollBehavior = "Vertical"
	ScrollBehaviorHorizontal ScrollBehavior = "Horizontal"
	ScrollBehaviorBoth       ScrollBehavior = "Both"
)

// Table is the classic layout table (Forms$Table, ako/mxcli#1004 and #2622): a
// grid of cells, each holding widgets, with one width per column. It is a
// layout widget, not a data grid.
//
// The shape is Studio Pro's, measured on 33 tables in two Marketplace modules
// (MxModelReflection 9.1.0, Excel Importer 11.2.3) as Studio Pro 10.24 stored
// them and as `mx module-import` 11.17 re-stored them — identical: Rows (one
// Forms$TableRow per row), ColumnWidths (one Forms$TableColumn per column),
// and Cells, a flat list of Forms$DbTableCell in row-major order that covers
// every grid position exactly once. The metamodel's Columns /
// Forms$TableCell are not what is stored (see modelsdk/gen/pages Table).
type Table struct {
	BaseWidget
	// WidthUnit is "Weight" (Studio Pro's default, all 33 measured) or
	// "Pixels". Empty writes the default.
	WidthUnit    string       `json:"widthUnit,omitempty"`
	ColumnWidths []int        `json:"columnWidths,omitempty"`
	Rows         []*TableRow  `json:"rows,omitempty"`
	Cells        []*TableCell `json:"cells,omitempty"`
}

// DefaultTableWidthUnit is what Studio Pro writes for a new table.
const DefaultTableWidthUnit = "Weight"

// TableRow is a table row (Forms$TableRow). Like a layout grid row it has no
// name; it has an appearance and its own visibility, and nothing else.
type TableRow struct {
	model.BaseElement
	Class                 string                         `json:"class,omitempty"`
	Style                 string                         `json:"style,omitempty"`
	DynamicClasses        string                         `json:"dynamicClasses,omitempty"`
	DesignProperties      []DesignPropertyValue          `json:"designProperties,omitempty"`
	ConditionalVisibility *ConditionalVisibilitySettings `json:"conditionalVisibility,omitempty"`
}

// TableCell is one cell (Forms$DbTableCell). Row and Column are its 0-based
// top-left grid position, RowSpan and ColSpan its extent (stored as Height and
// Width).
type TableCell struct {
	model.BaseElement
	Row              int                   `json:"row"`
	Column           int                   `json:"column"`
	RowSpan          int                   `json:"rowSpan"`
	ColSpan          int                   `json:"colSpan"`
	IsHeader         bool                  `json:"isHeader,omitempty"`
	Class            string                `json:"class,omitempty"`
	Style            string                `json:"style,omitempty"`
	DynamicClasses   string                `json:"dynamicClasses,omitempty"`
	DesignProperties []DesignPropertyValue `json:"designProperties,omitempty"`
	Widgets          []Widget              `json:"widgets,omitempty"`
}
