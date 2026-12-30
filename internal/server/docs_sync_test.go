package bcserver

// Documentation checks.
//
// The tool tables in docs/components/*.md and the component map in
// docs/README.md are generated from the live registry, so they cannot drift
// from the code. After adding, renaming or re-tiering a tool, run
//
//	make docs        (go test ./internal/server -run TestDocs -update)
//
// Without -update these tests fail when a generated block is stale, a tool has
// no component page, a doc names a tool path that does not exist, or a relative
// link or anchor is broken.

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/roel-c/bc-admin-mcp/internal/bigcommerce"
	"github.com/roel-c/bc-admin-mcp/internal/discovery"
	"github.com/roel-c/bc-admin-mcp/internal/session"
	"github.com/stretchr/testify/require"
)

var updateDocs = flag.Bool("update", false, "rewrite the generated blocks in docs/")

// componentPage maps a page in docs/components/ to the tool paths it owns. A
// tool belongs to the page with the longest matching prefix.
type componentPage struct {
	file     string
	title    string
	prefixes []string
	pkg      string // directory holding the handlers
}

var componentPages = []componentPage{
	{"products.md", "Products and variants", []string{"catalog/products", "catalog/variants"}, "internal/tools/catalog"},
	{"categories.md", "Categories", []string{"catalog/categories", "catalog/products/assign_categories", "catalog/products/unassign_categories"}, "internal/tools/catalog"},
	{"brands.md", "Brands", []string{"catalog/brands"}, "internal/tools/catalog"},
	{"channels.md", "Channels and MSF", []string{"catalog/channels", "catalog/products/channel_assignments", "catalog/products/channel_summary"}, "internal/tools/catalog"},
	{"localization.md", "Localization", []string{"catalog/localization"}, "internal/tools/catalog"},
	{"pricelists.md", "Price lists", []string{"catalog/pricelists"}, "internal/tools/catalog"},
	{"orders.md", "Orders", []string{"orders"}, "internal/tools/orders"},
	{"customers.md", "Customers", []string{"customers"}, "internal/tools/customers"},
	{"promotions.md", "Promotions and coupons", []string{"marketing"}, "internal/tools/promotions"},
	{"inventory.md", "Inventory", []string{"inventory"}, "internal/tools/inventory"},
	{"carts.md", "Carts and checkout", []string{"carts"}, "internal/tools/carts"},
	{"storefront.md", "Storefront scripts", []string{"storefront"}, "internal/tools/storefront"},
	{"webhooks.md", "Webhooks", []string{"webhooks"}, "internal/tools/webhooks"},
	{"b2b-companies.md", "B2B companies and users", []string{"b2b/companies", "b2b/channels"}, "internal/tools/b2b"},
	{"b2b-quotes-orders.md", "B2B quotes and orders", []string{"b2b/quotes", "b2b/orders"}, "internal/tools/b2b"},
	{"b2b-payments.md", "B2B invoices and payments", []string{"b2b/invoices", "b2b/receipts", "b2b/payment_records", "b2b/payments", "b2b/companies/payments", "b2b/companies/credit", "b2b/companies/payment_terms"}, "internal/tools/b2b"},
	{"b2b-sales.md", "B2B sales staff and shopping lists", []string{"b2b/sales_staff", "b2b/super_admins", "b2b/companies/super_admins", "b2b/shopping_lists"}, "internal/tools/b2b"},
}

// maxComponentPageBytes keeps every page cheap to load whole (~7k tokens).
const maxComponentPageBytes = 28 * 1024

const (
	generatedBegin = "<!-- generated:begin (make docs) -->"
	generatedEnd   = "<!-- generated:end -->"
)

var repoRoot = filepath.Join("..", "..")

func fullTestRegistry(t *testing.T) *discovery.Registry {
	t.Helper()
	reg := discovery.NewRegistry()
	registerCategories(reg, true) // include b2b: its tools are documented too

	cfg := testBigCommerceConfig()
	bc := bigcommerce.NewClient(cfg, slog.Default())
	t.Cleanup(func() { bc.Close() })
	b2bClient := bigcommerce.NewB2BClient(cfg.StoreHash, cfg.AuthToken, cfg.MaxRetries, slog.Default())
	t.Cleanup(func() { b2bClient.Close() })
	registerTools(reg, bc, b2bClient, session.NewStore(cfg.CacheTTL))
	return reg
}

// underPath reports whether path is prefix or sits below it.
func underPath(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

// toolsByPage assigns every registered tool to its component page.
func toolsByPage(t *testing.T, reg *discovery.Registry) map[string][]string {
	t.Helper()
	pages := map[string][]string{}
	for _, tool := range reg.ListToolPaths() {
		file, longest := "", 0
		for _, page := range componentPages {
			for _, prefix := range page.prefixes {
				if underPath(tool, prefix) && len(prefix) > longest {
					file, longest = page.file, len(prefix)
				}
			}
		}
		require.NotEmpty(t, file, "tool %s has no component page: add its prefix to componentPages", tool)
		pages[file] = append(pages[file], tool)
	}
	for _, tools := range pages {
		sort.Strings(tools)
	}
	return pages
}

var handlerFuncName = regexp.MustCompile(`\.\(\*?(\w+)\)\.(\w+)-fm$`)

// handlerSource returns the handler method and the file that declares it.
func handlerSource(t *testing.T, pkgDir string, def *discovery.ToolDef) (method, file string) {
	t.Helper()
	name := runtime.FuncForPC(reflect.ValueOf(def.Handler).Pointer()).Name()
	m := handlerFuncName.FindStringSubmatch(name)
	require.NotNil(t, m, "%s: handler %s is not a method value", def.Path, name)

	decl := regexp.MustCompile(`(?m)^func \(\w+ \*?` + m[1] + `\) ` + m[2] + `\(`)
	files, err := filepath.Glob(filepath.Join(repoRoot, pkgDir, "*.go"))
	require.NoError(t, err)
	for _, f := range files {
		src, err := os.ReadFile(f)
		require.NoError(t, err)
		if decl.Match(src) {
			return m[2], filepath.Base(f)
		}
	}
	require.Failf(t, "handler not found", "%s: %s is not declared in %s", def.Path, name, pkgDir)
	return "", ""
}

// argumentList renders a tool's arguments: required first, marked with *;
// arrays end in [] and objects in {}. confirmed is implied by the tier.
func argumentList(def *discovery.ToolDef) string {
	schema := def.Tool.InputSchema
	names := make([]string, 0, len(schema.Properties))
	for name := range schema.Properties {
		if name != "confirmed" {
			names = append(names, name)
		}
	}
	required := func(name string) bool { return slices.Contains(schema.Required, name) }
	sort.Slice(names, func(i, j int) bool {
		if required(names[i]) != required(names[j]) {
			return required(names[i])
		}
		return names[i] < names[j]
	})
	for i, name := range names {
		label := name
		if prop, ok := schema.Properties[name].(map[string]any); ok {
			switch prop["type"] {
			case "array":
				label += "[]"
			case "object":
				label += "{}"
			}
		}
		if required(name) {
			label += "*"
		}
		names[i] = label
	}
	if len(names) == 0 {
		return "none"
	}
	return "`" + strings.Join(names, "`, `") + "`"
}

func renderToolTable(t *testing.T, reg *discovery.Registry, page componentPage, tools []string) string {
	t.Helper()
	var table, arguments strings.Builder
	table.WriteString("| Tool | Tier | What it does | Handler |\n|---|---|---|---|\n")
	for _, path := range tools {
		def := reg.GetTool(path)
		method, file := handlerSource(t, page.pkg, def)
		summary := strings.ReplaceAll(def.Summary, "|", `\|`)
		fmt.Fprintf(&table, "| `%s` | %s | %s | `%s` in `%s` |\n", path, def.Tier, summary, method, file)
		fmt.Fprintf(&arguments, "- `%s`: %s\n", path, argumentList(def))
	}
	return table.String() + "\n### Arguments\n\n" + arguments.String()
}

func renderComponentMap(pages map[string][]string) string {
	var b strings.Builder
	total := 0
	b.WriteString("| Component | Tool paths | Tools | Handlers |\n|---|---|---|---|\n")
	for _, page := range componentPages {
		total += len(pages[page.file])
		fmt.Fprintf(&b, "| [%s](./components/%s) | `%s` | %d | `%s/` |\n",
			page.title, page.file, strings.Join(page.prefixes, "`, `"), len(pages[page.file]), page.pkg)
	}
	fmt.Fprintf(&b, "\n%d tools in total, counting the gated `b2b` root.\n", total)
	return b.String()
}

// syncGenerated compares the generated block in a doc with want, rewriting it
// under -update.
func syncGenerated(t *testing.T, docPath, want string) {
	t.Helper()
	raw, err := os.ReadFile(docPath)
	require.NoError(t, err)
	doc := string(raw)
	begin, end := strings.Index(doc, generatedBegin), strings.Index(doc, generatedEnd)
	require.True(t, begin >= 0 && end > begin, "%s: missing generated block markers", docPath)

	updated := doc[:begin] + generatedBegin + "\n" + want + doc[end:]
	if updated == doc {
		return
	}
	if !*updateDocs {
		t.Errorf("%s: generated block is stale. Run: make docs", docPath)
		return
	}
	require.NoError(t, os.WriteFile(docPath, []byte(updated), 0o644))
}

func TestDocs_GeneratedBlocksMatchRegistry(t *testing.T) {
	reg := fullTestRegistry(t)
	pages := toolsByPage(t, reg)
	for _, page := range componentPages {
		syncGenerated(t, filepath.Join(repoRoot, "docs", "components", page.file),
			renderToolTable(t, reg, page, pages[page.file]))
	}
	syncGenerated(t, filepath.Join(repoRoot, "docs", "README.md"), renderComponentMap(pages))
}

func TestDocs_ComponentPagesStaySmall(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(repoRoot, "docs", "components", "*.md"))
	require.NoError(t, err)
	for _, f := range files {
		info, err := os.Stat(f)
		require.NoError(t, err)
		if info.Size() > maxComponentPageBytes {
			t.Errorf("%s is %d bytes (limit %d): split the page or cut prose", f, info.Size(), maxComponentPageBytes)
		}
	}
}

var (
	markdownLink = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	inlineCode   = regexp.MustCompile("`([^`\n]+)`")
	toolPathLike = regexp.MustCompile(`^[a-z0-9_]+(/[a-z0-9_]+)+$`)
	anchorStrip  = regexp.MustCompile(`[^\p{L}\p{N}\-_ ]`)
)

// splitFences returns the doc's lines outside fenced code blocks.
func splitFences(doc string) []string {
	var lines []string
	fenced := false
	for _, line := range strings.Split(strings.ReplaceAll(doc, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
			continue
		}
		if !fenced {
			lines = append(lines, line)
		}
	}
	return lines
}

// headingAnchors returns the GitHub anchor of every heading in the doc.
func headingAnchors(lines []string) map[string]bool {
	anchors := map[string]bool{}
	seen := map[string]int{}
	for _, line := range lines {
		text := strings.TrimLeft(line, "#")
		if text == line || !strings.HasPrefix(text, " ") {
			continue
		}
		slug := strings.ReplaceAll(anchorStrip.ReplaceAllString(strings.ToLower(strings.TrimSpace(text)), ""), " ", "-")
		if n := seen[slug]; n > 0 {
			anchors[fmt.Sprintf("%s-%d", slug, n)] = true
		} else {
			anchors[slug] = true
		}
		seen[slug]++
	}
	return anchors
}

// linkedDocs reads every markdown file reachable by relative links from the
// two entry points, reporting broken links on the way.
func linkedDocs(t *testing.T) map[string][]string {
	t.Helper()
	docs := map[string][]string{}
	type link struct{ from, file, anchor string }
	var links []link

	queue := []string{"AGENTS.md", "README.md"}
	for len(queue) > 0 {
		file := queue[0]
		queue = queue[1:]
		if _, done := docs[file]; done {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(repoRoot, file))
		require.NoError(t, err)
		docs[file] = splitFences(string(raw))
		for _, m := range markdownLink.FindAllStringSubmatch(strings.Join(docs[file], "\n"), -1) {
			if strings.Contains(m[1], "://") || strings.HasPrefix(m[1], "mailto:") {
				continue
			}
			target, anchor, _ := strings.Cut(m[1], "#")
			resolved := file
			if target != "" {
				resolved = filepath.Join(filepath.Dir(file), target)
			}
			if _, err := os.Stat(filepath.Join(repoRoot, resolved)); err != nil {
				t.Errorf("%s: broken link %s", file, m[1])
				continue
			}
			links = append(links, link{file, resolved, anchor})
			if strings.HasSuffix(resolved, ".md") {
				queue = append(queue, resolved)
			}
		}
	}
	for _, l := range links {
		if l.anchor != "" && docs[l.file] != nil && !headingAnchors(docs[l.file])[l.anchor] {
			t.Errorf("%s: no heading for #%s in %s", l.from, l.anchor, l.file)
		}
	}
	return docs
}

func TestDocs_LinksResolveAndPagesAreReachable(t *testing.T) {
	docs := linkedDocs(t)
	files, err := filepath.Glob(filepath.Join(repoRoot, "docs", "components", "*.md"))
	require.NoError(t, err)
	for _, f := range files {
		rel, err := filepath.Rel(repoRoot, f)
		require.NoError(t, err)
		if docs[rel] == nil {
			t.Errorf("%s is not linked from any doc", rel)
		}
	}
}

// TestDocs_ToolPathsExist fails when prose names a tool or category that is not
// registered. A line containing "no `<path>`" may name one deliberately.
func TestDocs_ToolPathsExist(t *testing.T) {
	reg := fullTestRegistry(t)
	roots := map[string]bool{}
	for _, category := range reg.ListCategoryPaths() {
		root, _, _ := strings.Cut(category, "/")
		roots[root] = true
	}
	for file, lines := range linkedDocs(t) {
		for _, line := range lines {
			for _, m := range inlineCode.FindAllStringSubmatch(line, -1) {
				path := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(m[1], "**"), "*"), "/")
				root, _, _ := strings.Cut(path, "/")
				if !roots[root] || !toolPathLike.MatchString(path) {
					continue
				}
				if reg.GetTool(path) == nil && !reg.HasCategory(path) && !strings.Contains(line, "no `"+path+"`") {
					t.Errorf("%s: %s is not a registered tool or category", file, m[1])
				}
			}
		}
	}
}
