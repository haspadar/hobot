# HTML extraction

[Reference](README.md) · [Recipes](../examples/)

## Structured HTML extraction

Use named `results` with `type: "html_value"` to extract JSON from the final plain response or the final browser DOM after `steps`. The same schema works with supplied HTML through `POST /extract`, without fetching a URL or starting Chromium. Omitting result selection preserves the existing raw-body behavior

```json
{
  "request": {"url": "http://127.0.0.1:8081/products"},
  "results": {
    "products": {
      "type": "html_value",
      "schema": {
        "selector": ".product",
        "all": true,
        "type": "object",
        "fields": {
          "name": {"selector": "h2"},
          "price": {"selector": ".price", "type": "int"},
          "url": {"selector": "a", "type": "attr", "attribute": "href"},
          "photo": {"selector": "img", "type": "attr", "attribute": "src"}
        }
      }
    }
  }
}
```

A successful fetch returns `{"status":200,"headers":{...},"results":{"products":[{"name":"Pear","price":17,"url":"/pear","photo":"pear.jpg"}]}}`. There is no `body` or implicit second copy of the HTML. `html_value` requires a named selection; `result`, `pointer`, selection-level `selector`, `from` and `body_encoding` cannot combine with it. Other named result types can be requested explicitly alongside it, sharing the existing aggregate output limit

For offline extraction, replace the operation envelope with `{"html":"<article class=product>...</article>","results":{...}}` and post to `/extract` using `Content-Type: application/json`. Success is `{"results":{...}}`, without an invented upstream status or headers. `html`, 1–8 named `html_value` results and optional `html_max_nodes` are accepted. This endpoint uses no fetcher, proxy, solver or browser. It works in the normal server, whose Chromium process still starts only on a browser request

| Schema option | Meaning |
| --- | --- |
| `selector` | CSS descendants relative to the current element; cannot combine a nonempty value with `xpath` |
| `xpath` | Alternative element path at any schema level; see [XPath selection](#xpath-element-selection). If both selection strings are omitted or empty, use the current element (document at the root) |
| `all` | Default false: first match or null; true: every match in document order as an array. `count` and `exists` always return scalars and reject true |
| `type` | `text` (default), `inner_html`, `attr`, `int`, `object`, `spaced_text`, `json_assignment`, `json_script`, `count`, `exists` or `query_param` |
| `fields` | Required nonempty named schemas for `object`, evaluated relative to each matched element |
| `attribute` | Required for `attr` and `query_param`; optional for `int` to convert an attribute instead of text |
| `param` | Required decoded URL query name for `query_param`; forbidden nonempty on other types |
| `required` | Default false; true makes a missing element, empty match set or missing attribute an error |

Text concatenates descendant text nodes, decodes HTML entities, collapses Unicode whitespace and trims edges. It skips script/style/template subtrees; it does not calculate browser visibility or add separators for block elements or `<br>`. Attributes are entity-decoded literal strings, including whitespace and relative URLs; no URL resolution, fetching or normalization occurs. A present empty string stays `""`, even with `required:true`. Missing optional attributes become null, including individual entries in `all` arrays

`inner_html` returns a string containing only the selected element's serialized children, preserving markup and whitespace, including `<p>`, `<a>` and `<br>`. It uses Go's `golang.org/x/net/html` serializer on the shared DOM in plain, browser and offline extraction, so HTML5 recovery, escaping and void-element formatting apply (for example, `<br>` becomes `<br/>`); it is not a byte-for-byte source slice. Script/style/template markup is retained as inert data. Domain-specific cleanup stays with the caller. It rejects `attribute` and `fields`, and follows the same selection, nested scope, `all`, optional missing/null, required and present-empty rules as `text`. No source page is added to the response

For example, `{"type":"html_value","schema":{"selector":".bio","type":"inner_html"}}` in named `results` extracts `<p>First<br>Next</p>` inside `.bio` as the JSON string `"<p>First<br/>Next</p>"`, without the `.bio` wrapper or neighboring content. Rendered bytes and traversal consume the existing output/work budgets and observe context cancellation

`inner_html` requires an element: a bare schema at document scope fails extraction. An empty selector can read the current element inside a selected record. Selected HTML raw-text elements such as `script` and `style` retain literal child text under the Go serializer's HTML namespace rules

`int` trims surrounding whitespace and accepts only a signed base-ten int64 (optional `+`/`-`, leading zeros allowed). Empty strings, separators, units, decimals and overflow are errors; they never silently become zero or null. `object` accepts only `fields`, with no attribute; scalar types reject fields. One failure aborts all named results, with a result name and field/index path where applicable

Supported CSS includes type, universal, class, ID and attribute selectors, descendant/child/adjacent/general sibling combinators, and comma groups. Selectors stay within their current scope, exclude the scope itself unless empty, preserve document order and deduplicate group matches. Pseudo-classes, pseudo-elements and CSS escapes are rejected. This deliberately bounded subset has the same behavior in plain, browser and offline extraction

### XPath element selection

Use `xpath` instead of `selector` at any schema node. Fields may mix CSS and XPath freely; `all`, `required`, `fields`, `text`, `inner_html`, `attr` and `int` keep the same behavior. XPath selects elements, then the existing type converts them; select attributes with `type:"attr",attribute:"href"`, not a terminal `/@href`. This [executable mixed CSS/XPath recipe](../examples/html-extraction/) includes a complete offline HTTP request and checked expected response

```json
{"selector":".product","all":true,"type":"object","fields":{"name":{"xpath":".//h2","required":true},"price":{"xpath":".//b[normalize-space(.)=\"Price\"]/../i","type":"int"},"url":{"selector":"a","type":"attr","attribute":"href"}}}
```

The supported subset uses XPath 1.0-style element paths and predicates on the same HTML5 DOM in `/extract`, plain `/fetch` and browser `/fetch`. Outer paths use ASCII element names and contiguous path tokens; whitespace is supported around the expression and inside predicates. Function argument counts are validated. It is not a full XPath 1.0 implementation or a browser `document.evaluate` wrapper

| Supported syntax | Examples and behavior |
| --- | --- |
| Absolute/relative element paths, wildcard, `.` and `..` | `//tr[td]`, `.//a`, `div/h2`, `./h2`, `*`, `self::article` |
| Axes | `child`, `descendant`, `descendant-or-self`, `self`, `parent`, `ancestor`, `ancestor-or-self`, `following-sibling`, `preceding-sibling`; `attribute` or `@` inside predicates only |
| Predicates | Existence, comparisons, `and`/`or`, numbers and nested paths, including `//h1[span[contains(@class,"is_online")]]` |
| Position predicates | `//h3[normalize-space(.)="Introduction"]/following-sibling::div[1]`; `[1]` is relative to each step's context, not a global first match |
| Predicate functions/node tests | Only `normalize-space`, `contains`, `concat`, `starts-with`, `not`, `boolean`, `position`, `last`, `count`, `true`, `false`, `text`, `node` |
| Class tokens and labels | `//div[contains(concat(" ",normalize-space(@class)," ")," info ")]/h2`, `.//b[normalize-space(.)="Price"]/../i` |

Each nested object record is an isolated root, without copying or detaching the DOM. `/h2` reads its direct h2 children and `//h2` searches inside that record; `..`, ancestors and sibling axes cannot inspect outside it, even inside predicates or absolute paths. `.` may select the record itself. Results are deduplicated and returned in document order; reverse sibling `[1]` still means the nearest preceding sibling. All matches are evaluated even when `all` is false, then the first in document order is returned

Unsupported expressions are rejected: namespaces/prefixed names, variables, unions (`|`), grouped outer paths, scalar outer expressions, terminal attribute/text/node selection, extension functions (including regex, `document()` and XPath 2+ functions), and the `following`, `preceding` and `namespace` axes. In addition, `position()` or `last()` cannot appear anywhere in an expression containing a reverse axis (`ancestor`, `ancestor-or-self`, `preceding-sibling`); use numeric predicates such as `[1]`. These restrictions avoid observed incorrect engine results for general following/preceding positions and reverse-axis `position()`; they are not claims of XPath equivalence

The engine is pinned to [antchfx/xpath](https://github.com/antchfx/xpath) with a bounded in-memory navigator. Known deviation: its `normalize-space()` collapses Unicode whitespace (including NBSP), whereas XPath 1.0 specifies XML whitespace only. Predicate string-values concatenate all descendant text without extraction normalization and include script/style/template text; the final `text` conversion still excludes those subtrees and collapses Unicode whitespace. Tag names follow HTML5 parsing, normally lowercase; this is HTML extraction, not namespace-aware XML processing. Expressions never resolve entities externally, fetch documents or load resources

| Bound | Limit |
| --- | --- |
| HTML source, after plain decompression or browser DOM snapshot | 4 MiB UTF-8 bytes |
| Offline JSON request | 8 MiB including escaped HTML and schemas |
| HTML tokens and resulting DOM nodes | 50,000 each |
| DOM depth | 256 |
| Schema nodes and depth | 128 nodes and 8 levels per named schema |
| Field/result names | 1–64 bytes |
| CSS selectors | 256 bytes, 16 compounds per group, 8 groups |
| XPath expressions | 1024 bytes; documented element-path and predicate subset |
| Attribute names | 128 bytes |
| Extraction work | 2,000,000 units shared across schemas for one document: CSS traversal/matching, XPath navigator calls/order comparisons, inner HTML node traversal and writes, plus 1 unit per 64 bytes read for XPath string-values or written for inner HTML |
| Values | 4 MiB conservative intermediate budget per schema and 4 MiB encoded JSON across all named results |

All HTML schemas for one source share one parsed HTML5 tree. Malformed markup uses HTML5 recovery within these bounds. Extraction observes context cancellation; offline evaluation has a fixed 30-second ceiling and uses configured global operation slots before reading input. Scripts and resource URLs are inert in the Go extractor. Ordinary browser navigation and caller steps retain their existing JavaScript behavior; schemas never contain executable code

Invalid JSON, unknown fields, invalid schemas or unsupported selectors return service HTTP 400. Offline oversized JSON/source returns 413, and invalid HTML structure, work/output limits or missing/invalid extracted values return 422 with `error` and no partial results. A full global slot limit returns 503. Fetched extraction failures keep the existing service-error mapping (normally 502, deadline 504); network status/headers and retry/refusal policy are unchanged. In particular a plain HEAD/non-2xx/no-content response or initial browser refusal/no-content response retains the existing response shape instead of synthesizing structured values. Always check the API HTTP code and, for `/fetch`, upstream `status`

Run the [executable synthetic recipe](../examples/html-extraction/) for offline Go, offline HTTP, plain HTTP and optional final browser DOM extraction. No external targets are needed

### Ready text and inert JSON assignments

`spaced_text` inserts separators at every element boundary (including inline elements), skips script/style/template subtrees, decodes entities once through the DOM and collapses Unicode whitespace. It preserves escaped literal markup as text. Optional `exclude` is a bounded CSS selector whose matching descendant subtrees are omitted. It also works on `text`, preserving concatenation before whitespace normalization (for example `foo<b>bar</b>` stays `foobar`). Optional `stop_before` ends before the first matching element after the selected start; it continues in document order beyond the selected subtree, up to the current record root. Earlier boundary matches are ignored. Without `stop_before`, only the selected subtree is read. Nested records never expose outer content. At document scope the range may continue to the document end. If no boundary exists after the start, the range ends at the current record root

`json_assignment` requires `assignment`, an ASCII dotted identifier of 1–128 bytes, and a selected script element. It reads exactly one top-level standalone, semicolon-separated assignment of a strict JSON value following that identifier and `=`, without executing JavaScript. Quoted strings, template literals and comments are skipped as inert source. Repeated assignments, including a valid value followed by malformed state, are rejected as ambiguous. Assignment candidates inside parentheses, brackets or braces and mismatched or unclosed delimiters are rejected. This is a bounded statement recognizer, not a general JavaScript parser; newline-only statement separation is not supported. A regular expression literal immediately after an opening parenthesis (allowing whitespace/comments) is skipped inertly, including escapes and character classes. Its contents cannot introduce assignments or statement boundaries. Unterminated or multiline literals, slash in any other position, division operators and interpolated template literals are rejected rather than guessed with a partial JavaScript grammar. Plain quoted strings, non-interpolated templates and comments remain inert. Whitespace, semicolon or logical-OR suffixes are accepted; general JavaScript expressions, non-JSON object literals and malformed JSON fail. JSON strings retain their literal values, without HTML entity decoding. Missing optional script selections remain null; a selected script without the assignment fails

These types reject attributes and fields. `assignment` is forbidden on other types; `exclude` is accepted on `text` and `spaced_text`; `stop_before` is limited to `spaced_text`. Existing selection/all/required rules, context cancellation, work and output bounds apply. No script or resource URL is executed or fetched. The [ready-values recipe](../examples/ready-values/) runs against synthetic supplied HTML only

F`json_assignment` or `json_script`, optional `pointer` reuses RFC 6901 JSON Pointer (up to 1024 bytes); an empty pointer selects the whole value. A missing path is an error. Optional `value_type` checks the selected JSON type (`array`, `object`, `string`, `number`, `boolean`, `null`). Optional `items_type` requires `value_type:"array"` and checks each item against a JSON type. These constraints do not coerce values or confuse empty objects with arrays. These options also apply to `json_script`; they are forbidden on other conversion types. Use pointers to avoid returning unused page state

Set `search_all:true` on `json_assignment` to search all matched script candidates and return exactly one value. This cannot combine with `all:true`. Scripts containing only comments or unrelated code are skipped only when the configured assignment is absent. Malformed/unsupported assignments fail; two assignments in one script or across scripts fail as ambiguous. Without this option, existing first-match/all selection rules apply. `search_all` is forbidden on other types

`json_script` reads the complete strict JSON text of a selected script element, without JavaScript execution or entity decoding. Trailing non-JSON, malformed input, missing pointers and type mismatches fail. Pointer/type constraints and existing source, work and output budgets apply; numeric tokens and object/array shapes are retained. `assignment` and `search_all` are forbidden.

### XPath text exclusions

For `text` (including the default type) and `spaced_text`, `exclude_xpath` is an alternative to CSS `exclude`. Both nonempty options together fail validation. Empty options have no effect; other types reject nonempty `exclude_xpath`.

```json
{"selector":".comment-text","type":"spaced_text","exclude_xpath":"./p[not(@*)][not(preceding-sibling::node()[normalize-space(.)!=\"\"])]"}
```

This removes a leading attribute-free `p` only when no earlier sibling node has non-whitespace string content. Later bare text and inline elements remain. If bare text or an inline element with text precedes the paragraph, it stays. A paragraph with attributes also stays.

Exclusions use the same bounded element-path XPath subset and 1024 UTF-8 byte limit as `xpath`. Each selected element is the isolated root: absolute paths, parent, ancestor and sibling axes, including those inside predicates, cannot inspect outside it. Only matching strict descendant element subtrees are omitted; selecting the root itself has no effect. Non-element results fail the operation without partial values. No matching descendants leave the text unchanged.

Exclusions share the parsed document's work budget and operation cancellation context, and retain existing output limits. They never mutate the DOM, so other fields and records see the original content. Text normalization, `br_newline`, `preserve_whitespace` and pattern processing retain their normal ordering after exclusion. With `stop_before`, XPath exclusion remains inside the selected element and does not exclude later siblings in the range; CSS `exclude` retains its existing range behavior.

The same schema works with supplied HTML through `POST /extract` and fetched HTML or browser DOM through `POST /fetch` using `html_value`.


### Plain response charset

Plain `html_value` decodes response bytes using the standard `golang.org/x/net/html/charset` detector (BOM, HTTP charset, early meta declaration, then HTML fallback). Parsing receives UTF-8 and the decoded source must fit the existing 4 MiB HTML bound. Successfully read empty HTML is parsed as an empty HTML5 document, just as empty supplied HTML in `/extract`: missing optional sets return `[]`, optional singles return `null`, and required missing values still fail. Ordinary raw-body and base64 modes retain their existing byte behavior. Browser and offline HTML are already Unicode and do not use response charset detection

### Plain XML text selection

Use named `xml_value` results on plain `/fetch` only:

```json
{"mode":"plain","request":{"url":"http://127.0.0.1:8081/sitemap.xml.gz"},"results":{"locations":{"type":"xml_value","xml_schema":{"path":["urlset","url","loc"],"namespace":"http://www.sitemaps.org/schemas/sitemap/0.9","text_prefix":"https://example.invalid/catalog/"}}}}
```

`path` is an exact root-relative sequence of 1–32 local element names, each 1–128 UTF-8 bytes. `namespace` is the namespace URI applied to every component (empty means no namespace); prefixes in names are forbidden. The result is an array of descendant texts in document order, retaining whitespace and decoding XML entities once. Missing matches return `[]`; empty elements produce `""`. Optional `text_prefix` is a literal, case-sensitive prefix applied to complete extracted text before output; empty selects all. Optional `trim_space` (default false) trims surrounding Unicode whitespace before filtering and returning text. Namespace and prefix are at most 1024 UTF-8 bytes

HTTP content decoding runs first; gzip-file magic bytes then enable one gzip layer, independent of file extension or Content-Type. The existing structured source policy bounds both HTTP-decoded and file-decoded bytes to 16 MiB. XML depth is limited to 256 and token count to 1,000,000. DTD/directives, unknown entities, malformed XML and multiple roots fail. Only UTF-8 XML is supported; an optional UTF-8 BOM is accepted only at byte zero. Duplicate lexical/expanded attributes and undeclared namespace prefixes fail. Non-UTF-8 XML declarations fail. No external entities or nested URL resources are loaded. Gzip checksums are checked for accepted input. Cancellation is checked between XML tokens

Encoded JSON values across named results remain limited to 4 MiB. A large sitemap may fit the input bound while its selected texts exceed the output bound: use an explicit `text_prefix` to return the required subset. Oversized results fail atomically with the existing fetched-extraction service error; they are never truncated. XML does not use HTML recovery, CSS or XPath and is unavailable for browser/offline extraction

Reproduce charset, gzip-file, namespace, ordered text, 7–8 MiB / 50,000-element output bounds and failure cases locally with `go test ./internal/hobot -run TestStructured -count=1`. All fixtures use loopback or in-memory synthetic data

### Bounded raw text matches

Plain and browser named `regex_matches` accept `pattern`, a nonempty RE2 expression of at most 1024 UTF-8 bytes. For example, `{"type":"regex_matches","pattern":"[A-Za-z0-9._/-]+_orig\\.jpg"}` returns complete non-overlapping matches in source order, including strings inside comments and inline scripts. Capture groups do not change the returned values. Boundary assertions (anchors and word boundaries) and patterns capable of matching empty text are rejected; no matches return `[]`

HTTP-decoded source is charset-decoded using the same standard detector as HTML. Both input and decoded text are bounded to 16 MiB. At most 10,000 matches and 4 MiB encoded JSON across named results are allowed; excess fails atomically without truncation. Patterns compile to at most 4096 RE2 instructions. Before searching, `(decoded source bytes + 1) × compiled instruction count` must not exceed 16,777,216 work units; this conservative limit can reject large sources below the byte limit. During search, every rune-reader call (including lookahead, EOF and repeated suffix reads) charges the compiled instruction count against one shared 16,777,216-unit budget. Cancellation is checked on every call; any reader limit or cancellation fails atomically, without background goroutines. Patterns use Go's bounded RE2 engine with no backreferences or lookaround. Matches never trigger URL requests or script execution. This selection is unavailable in offline extraction. Reproduce with `go test ./internal/hobot -run TestStructuredText -count=1`

### Selected text patterns and line breaks

For `text`, `attr` and `spaced_text`, optional nonempty `pattern` selects the first RE2 match after extraction and `exclude` (`text` with pattern preserves internal TAB/LF and trims surrounding whitespace; `spaced_text` remains normalized). Anchors are supported, including multiline flags. `group` defaults to 0 (the complete match); 1 selects the first capture. Negative or nonexistent capture indices and nonzero group without pattern fail validation. No match or a nonparticipating optional capture returns null, even with required; `all:true` omits these values. Participating empty matches remain empty strings. A single schema still evaluates only the first selected element

For `text`, `br_newline:true` inserts one newline per nonexcluded `br`, preserving consecutive and edge breaks. Whitespace normalizes separately within each line; other inline elements concatenate as before. Source newlines also delimit lines with this option. It combines with `exclude` and `pattern`; other types reject this flag. Existing defaults are unchanged

Patterns are limited to 1024 UTF-8 bytes and 4096 compiled RE2 instructions, without lookaround or backreferences. Each document shares 16,777,216 pattern work units across schema reads. Before a match, `(text bytes + 1) × instructions` must fit the remaining budget. Every rune read, including lookahead and EOF, charges the instruction count and checks cancellation. Existing DOM, source, evaluation and output bounds remain active; failures are atomic

Example schema: `{"selector":"a","type":"attr","attribute":"href","pattern":"^/item/([0-9]+)$","group":1}` returns `"17"` from `/item/17`. See the [field transformations fixture](../examples/html-extraction/field-transformations.json), whose supplied HTML can be posted directly to `/extract`; reuse its results in `/fetch`

For single `text`, `split` is a nonempty literal delimiter up to 128 bytes applied after optional pattern selection and `remove_pattern`. It returns an array retaining empty parts; missing optional elements and pattern mismatches return `[]`. Optional `remove_pattern` also accepts single spaced_text and replaces every RE2 match with one literal space before splitting. Split output is limited to 10,000 parts. Omitted or empty split/remove_pattern retains the default behavior

For single `text` with pattern, `match_all:true` returns all nonoverlapping matches or participating captures, with a limit of 10,000 matches and `[]` for absent selections. It cannot combine with `all`, `split` or `remove_pattern`. Explicitly selected script text is inert raw text whenever pattern is supplied; ordinary text continues to exclude scripts. Anchors remain relative to the complete selected text

`text` also accepts `stop_before`: traversal starts after the selected subtree and ends before the first later matching CSS element within the current record. With `br_newline:true` and stop_before, paragraph boundaries as well as br emit newlines; other inline content concatenates. Paragraph boundaries can produce leading, trailing or consecutive newlines. Without stop_before only selected descendants are read. Whole-string remove_pattern and match_all reserve twice `(text bytes + 1) × instructions` from the shared pattern budget and check cancellation before and after bounded execution

For `text`, `preserve_whitespace:true` retains source whitespace exactly after DOM entity decoding and exclusion, without trimming edges. It combines with `br_newline`, pattern and ranges. For example `<p>A  B <br>C &nbsp; Town</p>` yields `A  B \nC \u00a0 Town` with both flags enabled

## Explicit inert assignment carriers

The default `json_assignment` accepts strict JSON directly. Set `wrapper:"json_parse_stringify"` to require exactly `JSON.parse(JSON.stringify(<strict JSON>))`. Only ASCII whitespace between fixed tokens is allowed; comments inside the wrapper, alternate calls, extra arguments and trailing expressions are rejected. No JavaScript runs. This option reads the literal JSON, without JavaScript roundtrip coercion or precision loss. Existing pointer/type checks, bounds and duplicate detection apply, including across scripts with `search_all:true`. A direct JSON value fails when this wrapper is requested

For this synthetic page:

```html
<script>context.locationData = JSON.parse(JSON.stringify({"id":1,"breadcrumbs":[{"name":"A"}]}));</script>
```

Post to `/extract`:

```json
{"html":"<script>context.locationData = JSON.parse(JSON.stringify({\"id\":1,\"breadcrumbs\":[{\"name\":\"A\"}]}));</script>","results":{"location":{"type":"html_value","schema":{"selector":"script","type":"json_assignment","assignment":"context.locationData","wrapper":"json_parse_stringify","search_all":true}}}}
```

Response: `{"results":{"location":{"id":1,"breadcrumbs":[{"name":"A"}]}}}`

Post to `/fetch` when a local fixture serves the same HTML:

```json
{"request":{"url":"http://127.0.0.1:8081/location"},"results":{"location":{"type":"html_value","schema":{"selector":"script","type":"json_assignment","assignment":"context.locationData","wrapper":"json_parse_stringify","search_all":true}}}}
```

The fetch response includes upstream status and headers plus the same `results`, without source HTML

For a single `let photos = [{"pfile":"a"}];` declaration, explicitly select `declaration:"let"`. This requires a simple ASCII identifier, one declarator and a terminating semicolon. Independent code after the semicolon remains inert. `const`, `var`, comma declarators, missing semicolons and repeated assignments fail. Without the option declarations remain unsupported. The option can combine with the explicit wrapper

Post to `/extract`:

```json
{"html":"<script>let photos = [{\"pfile\":\"a\"}]; run();</script>","results":{"photos":{"type":"html_value","schema":{"selector":"script","type":"json_assignment","assignment":"photos","declaration":"let","value_type":"array"}}}}
```

Post to `/fetch`:

```json
{"request":{"url":"http://127.0.0.1:8081/photos"},"results":{"photos":{"type":"html_value","schema":{"selector":"script","type":"json_assignment","assignment":"photos","declaration":"let","value_type":"array"}}}}
```

Both return `results.photos` equal to `[{"pfile":"a"}]`. Unknown carrier option values and options on other types fail schema validation

## Larger bounded documents

Both `/fetch` and `/extract` accept top-level `html_max_nodes` with named `html_value` results. Omitted or zero uses the existing 50000 token/node limit; explicit integers 1–100000 change only the token and DOM node budget for that request. For example add `"html_max_nodes":75000` alongside `request` or `html` and `results` in the requests above. Both token count and parsed DOM node count must fit. Source bytes, DOM depth, work, output and deadline limits remain unchanged. Values outside 0–100000 and use without named HTML results fail validation before fetching

`json_script` and named `json_value` accept `html_text_paths`, up to 16 unique RFC6901 paths relative to the selected JSON value. `*` selects array elements only; use canonical indices for individual elements. Missing fields or null remain unchanged; non-null leaves must be strings and incompatible intermediate types fail. Selected strings use inert `spaced_text` conversion (scripts, styles, templates and comments contribute no text), preserving other fields and exact JSON numbers. Limits per transformation: 1024 bytes and 32 tokens per path, 100000 traversal visits, 1024 strings, 4 MiB aggregate HTML, 50000 DOM nodes and 2000000 HTML work units. Existing HTML depth, cancellation and JSON output limits apply. Overlapping paths are evaluated in supplied order

```json
{"type":"json_value","pointer":"/full_profile","html_text_paths":["/profile/tx","/reviews/reviews/*/ed","/reviews/reviews/*/r"]}
```

### Counts, existence and URL query values

`count` returns the number of unique selected matches as a JSON integer, including zero when absent. It reads the full matching set without `all:true`. `exists` returns a JSON boolean: true if any match exists, false otherwise. Both return one scalar and reject `all:true`, `attribute`, `fields` and text/JSON conversion options. With `required:true`, an empty selection fails instead of returning zero or false. Empty paths keep the current-scope behavior (one current context, the document at root); CSS nonempty selectors search descendants

XPath can test the current object itself. For example, `{"selector":"article","all":true,"type":"object","fields":{"photos":{"selector":"img","type":"count"},"premium":{"xpath":"self::*[contains(@class,\"corner-premium\")]","type":"exists"}}}` counts each record's images and checks its class without inspecting neighboring records. `contains` tests a substring; use the documented class-token XPath idiom when token matching is needed

`query_param` requires `attribute` (for example `href`) and `param`, the exact decoded query name; both are 1–128 UTF-8 bytes. For example, `{"selector":"a","type":"query_param","attribute":"href","param":"id"}` reads a URL reference from the first matching link. Absolute, relative and query-only references are accepted without resolving or fetching the URL. HTML entities decode once through the DOM, then URL query names and values decode once: `%HH` escapes decode and `+` becomes a space. Parameter names are case-sensitive. The last duplicate wins, including duplicates with differently encoded names. `/item?id=first&amp;%69d=last%2Bvalue+here#id=ignored` therefore returns `"last+value here"`

Missing optional elements, attributes or parameters return null; `?id` and `?id=` return `""`, even when required. An empty attribute has no parameter. `required:true` turns absence into an error. `all:true` returns a value per selected element in document order, preserving null entries and empty strings, or `[]` for no matches. Malformed URLs or query escapes fail the entire operation, including malformed unrelated query parameters and unescaped semicolons; partial query results are never used. Fragments are not query parameters. This follows Go `net/url.Parse` and `net/url.ParseQuery` syntax

`param` is forbidden on other types. `query_param` rejects `fields` and text/JSON conversion options. All three types share offline `/extract`, plain `/fetch` and final browser DOM `/fetch` evaluation, source/output/work bounds and context cancellation. URL parsing reserves work in proportion to the attribute bytes. As with other extracted strings, JSON serialization uses Go's JSON string rules

## Offline string capture groups

Use `POST /extract` with `texts` instead of `html` when strings are already available, such as saved image links or identifiers. The endpoint processes literal strings without network access, HTML parsing, entity decoding, whitespace trimming or URL normalization. This mode accepts only named `regex_groups` results; `/fetch` does not accept that result type

```json
{
  "texts": ["/img/12/ab.jpg", "other"],
  "results": {
    "parts": {
      "type": "regex_groups",
      "pattern": "/([0-9]+)/([^/]+)\\.jpg$"
    }
  }
}
```

Response: `{"results":{"parts":[["12","ab"],null]}}`

Each result contains one entry per input in the original order, using only the first RE2 match. Entries contain capture groups 1 through n in pattern order, excluding the complete match. Named and nested groups keep the same numeric order. A missing match is `null`; a nonparticipating optional capture is `null` within its group array; a participating empty capture is `""`. Anchors, Unicode and empty matches are supported. Patterns must contain at least one capture group. An empty `texts` array returns an empty array for each result

Supply 1–8 named results with names of 1–64 UTF-8 bytes. `texts` must be an array of at most 10000 strings, with at most 4 MiB total decoded UTF-8 source bytes. Null and nonstring inputs fail. Do not combine `texts` with `html`, nonzero `html_max_nodes` or HTML/JSON selection options. Each selection accepts only `type` and `pattern`; invalid syntax, RE2-unsupported backreferences/lookaround and patterns without captures fail with HTTP 400

The endpoint shares its concurrency admission, 8 MiB request cap, 30 second deadline and 4 MiB aggregate encoded named-value limit with HTML extraction. Patterns are compiled once per request, capped at 1024 UTF-8 bytes and 4096 RE2 instructions. Before matching, the sum of `(source bytes + 1) × compiled instructions × 2` across every input and named result must fit 16777216 work units. Runtime matching also checks cancellation and bounds reader work. Excess source or request bytes return HTTP 413; work, output and cancellation failures return HTTP 422 with no partial results

Run the [offline string recipe](../examples/text-groups/) with `go run ./examples/text-groups`
