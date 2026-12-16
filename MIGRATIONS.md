# Migrations

Upgrade notes for taking an existing project from an older gosite to a newer
one. There is no `sync` command to do it for you — it was removed in 0.49.0
because deciding file by file produced upgrades that compiled and were still
wrong, silently. This is the procedure that replaced it.

**Thin sites** (a `gosite.yml`): run `gosite update`, then `gosite upgrade
<site>`. It does every local step and prints the sections below for the
versions it crosses; do what they say for Coolify (variables, image pulls).
The rest of this file is for legacy sites and for reading those sections.

Read the section for every version between the project's and the target one.
Find a legacy project's version per file:

```bash
cut -f3 <project>/.gosite/manifest.tsv | sort -u   # a project is usually a mix
```

**Legacy → thin**: see "Moving a legacy site to thin" below. A thin site is
upgraded with one command from then on.

---

## Moving a legacy site to thin

Written from the avanxo-dev pilot (0.65.5 → 0.75.2, avanxo-website#43; design:
`openspec/changes/migrate-sites-to-core-module/`). Work in a sandbox copy
(`GOSITE_HOME` and `GOSITE_WORKSPACE` redirected), never in the live project,
until the branch is ready. One site per PR, against `development`. No deploys,
no Cockpit data changes: every data step goes into the PR as an owner action.

1. **Capture the legacy build.** Start it on the current code against the
   local CMS. Fetch every GET route of `internal/app/router*.go`, plus
   `robots.txt`, `sitemap.xml`, `llms.txt`, the blog index and one article,
   and a 404. Fetch each twice: the second answer is the cached one. Record
   the status, `Content-Type`, `Cache-Control`, `X-Robots-Tag` and the body.
   Record which Redis keys the site writes outside its cache.
2. **Scaffold thin** in the sandbox with the same project, module, flavor,
   storage, database and gosite addons:
   `gosite create <site> -y --thin --tailwind --storage s3 --database mongodb --addons "Analytics Blog Forms Replica Webapp"`.
   The addons are separated by spaces. Then set `app_port`/`cms_port` (and
   `.gosite.env`) to the legacy ports. Do not run `go mod tidy` against a core
   version that is not tagged yet: the module proxy caches the miss for about
   half an hour.
3. **Templates → `theme/`.**
   - Copy `internal/views/{layout.html,components,pages}`.
   - Drop the local copies of core's partials (`consent`, `analytics-head`,
     `analytics-body`, `seo`); keep anything of the site's own that lives in
     the same files (avanxo's `data-analytics` tracking became
     `components/site-analytics.html`).
   - The layout calls `gosite:head`, `gosite:body-start` and `gosite:body-end`
     exactly once, with core's value (`.`).
   - Legacy pages read a flat map (`.Title`, `.Description`, the handler's own
     keys); core passes a `gosite.Page`. Rather than rewriting every template,
     the layout hands the pages a flat map: `{{$p := flat .}}` …
     `{{template "content" $p}}`. avanxo's `site/funcs.go` has `flat`.
   - Core renders every page once at startup with its own probe data, which
     knows none of the site's keys: `flat` fills a list of the site's keys
     (`pageKeys`) with empty values, or a template like `{{range seq .X}}`
     stops the site.
   - Keep theme copies of core's pages (for example the blog pages) when the
     site's Tailwind build needs their classes: Tailwind scans only the
     repository, so without them `styles.css` loses those utilities. A theme
     page with the same name replaces core's.
   - Pass the site's template functions with `gosite.WithFuncs` and test the
     theme with `gositetest.CheckTheme(t, theme(), gositetest.WithFuncs(...))`.
4. **Go code → `site/`.** Copy the handlers that are not template copies, and
   compare the rest with `src/templates` at the site's version, because only
   the differences are the site's.
   - Pages: `r.CachedRender(c, "<page>", build)`. The render function returns
     the data map instead of rendering into a buffer; keys come from the URL,
     so delete the hand-made cache keys.
   - CMS reads: `r.CMS()`. `Singleton` with an error is `SingletonErr`.
   - Forms: `cms.Client.Submit` and `UpdateSubmission`, never the content API.
     reCAPTCHA moves to the Forms addon: the site passes the visitor's token
     and handles `cms.ErrRecaptcha`.
   - Redis outside the cache: `r.State()`. Old unprefixed keys cannot be read
     through `State`; check whether they exist at all before planning a
     rename (avanxo's never did).
   - Core already serves robots, `llms.txt`, sitemap, favicon, health, purge,
     uploads, the blog and basic auth. Drop the site's copies, but check
     what the site added to them. avanxo added two pages to the sitemap; they
     now need `seoPages` entries.
5. **Cockpit.**
   - The site's own addons go to `cockpit/site-addons/` (since 0.73.0); a name
     of a gosite addon is refused.
   - Site settings from `cockpit/config.php` go to `config.local.php`.
   - A site with its own mail variables (`MAIL_*`) moves them to `SMTP_*` in
     Coolify, because `gosite.yml` can add variables to the app only.
6. **Composes.**
   - The site's variables go under `app_env` in `gosite.yml`.
   - Compare the variable names of every service in the legacy composes with
     the generated ones, and account for each variable that disappears in
     the PR.
   - `gosite generate` must leave no diff.
7. **Check.**
   - `go build`, `go vet`, `go test ./...` and `php -l` on `cockpit/`.
   - `docker compose config -q` on every compose.
   - Run the thin build against the same local CMS (its own Redis database),
     capture the same routes and compare. The body may differ only in blank
     lines and indentation, the head may only gain tags, and the status and
     headers must be the same.
   - Build the thin CMS image: it shows the PHP version, the addons load, and
     the site addons' `install.php` runs.
   - Test the forms end to end against it.
   - Run a site-wide purge (`{"scope":"all"}`) on a canary key.
   - Let the site's own CI (the Tailwind freshness check) run on the PR.
8. **PR.** List the owner actions:
   - the Coolify variables that move or appear (`SMTP_*`,
     `RECAPTCHA_SECRET_KEY` on the CMS, `SITE_URL`, `COCKPIT_SEC_KEY`);
   - the `formSettings` and `seoPages` entries;
   - the API key's role (`forms/manage`, `replica/manage`);
   - clearing `storage/cache/modules.cache.php` after the deploy;
   - the optional cleanup of the old cache keys.

   Rollback is reverting the merge.

---

## How to merge a project forward

Learned taking six client sites to 0.53.0 in September 2026. Every point below
is something a build, the test suite or a clean-looking merge let through.

### The manifest's version is a claim, not a fact

A site migrated by hand records the target version on files that were never
brought forward: soyarnold-dev's manifest said 0.49.12 for a home page that is
0.45.0 code. Merging against the claimed version makes every template change the
file missed look like a deletion by the project, and the merge silently drops
it. For each file take as base the template version that reproduces the
manifest hash exactly; failing that, the version whose rendered file is closest
to the project's.

### Old manifests do not cover the application

Manifests written before 0.44.0 track addons, compose and deploy files only -
nothing under `internal/`. There is no drift signal for the code that matters.
Scaffold the project twice in a sandbox, at its old version and the target, with
the options it was created with (`.gosite.env`, plus the addons in
`cockpit/addons`), using each tag's own `src/main.sh` and a redirected
`GOSITE_HOME`/`GOSITE_WORKSPACE`. Normalise what differs per project - host ports
in `docker-compose.yml`, the `sec-key` fallback in `cockpit/config.php` - and
confirm the old scaffold reproduces the hashes the manifest did record. Then
`git merge-file` project / old / new, file by file.

### "Edited" is often just old

Before resolving a conflict by hand, check whether the project's copy matches a
version gosite shipped - against every commit, not only tags, and comparing code
with comments stripped. On these sites Webapp was byte-identical to an untagged
commit from `main`, Forms' helper to gosite 0.12.0, and aga-growth-dev's cache
retry loop was the code later upstreamed from it. None of that is a local edit.
Take the target version and keep only what matches no release.

When a port of yours is still pending on the project, merge from the commit
before it. Otherwise its adaptations fight the template's native version of the
same feature and bury the real conflicts.

### A merge with zero conflicts can still be wrong

Both sides adding the same thing in different places merges cleanly and
duplicates it. Seen in this rollout, none caught by `git merge-file`:

- two `config()` methods in `Forms.php` - the CMS would not start;
- `ErrNotFound` and `SingletonErr` declared twice in `cms.go`;
- `categoryOf` defined twice in `analytics.js`, which JavaScript accepts;
- `analytics-body` and `consent-link` called twice in a layout - a second
  consent button, and GTM's noscript loaded twice.

After every merge run `php -l` over `cockpit/`, build, count each
`{{template ...}}` call in the layout, and diff the rendered page (below).

### Semantics a clean build hides

- **`content` versus `content.Map()`.** Template helpers that assert
  `map[string]any` fail on the named `cms.Content` type, and every block renders
  its fallback text with no error.
- **`cms.Items` pages at 100.** A caller written for the old client, which
  returned everything, silently counts only the first page.
- **Page discovery registers every file in `pages/`.** An htmx fragment file
  that defines no `content` block becomes a "page" and the boot probe panics.
  Register fragments by their own template names.
- **Mongo-direct projects** (lnequipos-v2) keep their `cms` package. Do not add
  `internal/cms/collection.go` or the reader tests that start a REST server.

### Redis keys under the project prefix are wiped by every purge

The site-wide purge SCANs `<project>:*` and spares only `:stale` keys. Anything
stored there that is not cache goes with it: ba-pow's vote limits ("one vote
per address, ever") and aga-growth-dev's last good financial signals both did.
Look for Redis writes outside `internal/cache` and `internal/seo`; move that
state to a prefix the purge cannot match (`<project>-state:`) and move the
existing keys with `RENAMENX` at startup, which keeps their TTL. Renaming the
constants alone resets the data at deploy.

### QA's REDIS_URL must never use database 1

`cockpit/config.php` pins Cockpit's memory to database 1, keyed by `MONGO_DB` -
production's API key registry is `<project>:app.api.keys` there. A QA page cache
on database 1 of the same server purges `<project>:*` and deletes it. The
template's own QA example currently suggests `/1`; use 2 or higher.

### Forms needs its config block

The Forms addon since 0.43.0 reads `trustedProxies` from the `forms` block of
`cockpit/config.php` and defaults to 0. Behind Traefik that keys the rate
limiter on the proxy's address - every visitor shares one bucket - and every
submission stores the proxy IP. Several projects had no block at all. Copy the
template's.

**Upgrading Forms is data-affecting:** the first time the Forms screen opens,
`ip` and `userAgent` are cleared from submissions older than
`personal_data_retention` (90 days by default). Decide before deploying; set it
to `0` to keep them.

### The stock tests assume the demo site

The template's view tests render with the scaffold's data. A project's layout
that indexes its own keys (`.Chat`, `.Globals`, a typed `.SEO`) fails them on
test data alone. Add the keys, or run the SEO render test on `home` only -
`NewRenderer`'s boot probe already executes every page with the data it needs.
Adapt what they check, never what they protect: check for the GTM fallback, not
for any `<noscript>` a layout carries.

### Prove the new build is the one answering

Diffing before and after proves nothing if the old container is still serving.
Check for something only the new code does - a response header the site did not
send before, or a canary Redis key that only the new purge removes.

---

## → 0.48.0 — the Webapp addon and CMS-driven SEO

The largest migration so far. It removes six addons, adds four routes, and
moves SEO out of page templates and into content.

### 1. Addons: install Webapp, remove the six it absorbs

**This is not optional and the order does not matter, but doing only half of it
breaks the site.** `Webapp` registers the same hooks as the addons it replaces
— `assets.asset.upload`, `app.filestorage.init`, `restApi.config`,
`content.item.save` — so a project carrying both fires every one of them twice:
duplicate REST routes, the asset path fix applied twice, a cache purge for
every purge.

```bash
cp -R <gosite>/src/addons/Webapp <project>/cockpit/addons/Webapp
rm -rf <project>/cockpit/addons/{AssetPathFix,AssetsUpload,CachePurge,CloudStorage,ModelManager,StarterContent}
```

Addons are baked into the CMS image, so this needs a rebuild, not a restart.

### 2. App files

New, no conflict possible:

```
internal/seo/seo.go
internal/seo/seo_test.go
internal/handlers/{robots,llms,favicon,sitemap}.go
```

Refreshed from the template — check the manifest first and only overwrite what
has **no** drift:

```
internal/app/app.go            # wires seo.New + views.WithSEO/WithFavicon/WithRobotsTxt
internal/app/router.go         # the four new routes
internal/handlers/handlers.go  # Deps.SEO, sitemapProviders
internal/cache/cache.go        # adds Get/Set, which internal/seo needs
internal/views/components/seo.html
```

`internal/cache/cache.go` is easy to miss. Without it the build fails with
`s.cache.Get undefined`.

### 3. The three files that usually carry local edits

`internal/views/render.go`, `internal/views/layout.html` and
`internal/blog/blog.go` are the files projects customise. **Merge, never
overwrite.** Use the project's recorded version as the merge base:

```bash
ver=$(grep $'^internal/views/render.go\t' <project>/.gosite/manifest.tsv | cut -f3)
git -C <gosite> show v$ver:src/templates/internal/views/render.go > /tmp/base.go
git -C <gosite> show v0.48.0:src/templates/internal/views/render.go > /tmp/new.go
sed -i '' "s|__MODULE__|$MODULE|g;s|__PROJECT__|$PROJECT|g" /tmp/base.go /tmp/new.go
cp <project>/internal/views/render.go /tmp/merged.go
git merge-file -L project -L "gosite $ver" -L "gosite 0.48.0" /tmp/merged.go /tmp/base.go /tmp/new.go
```

Conflicts seen in practice, both trivial:

- The project already defines `jsonData` — keep its copy, drop the one 0.48.0
  re-introduces.
- Default template data: both sides only **add** keys. Keep every key from both
  (`DarkHero`, `Header`, `Footer` from the project; `Path`, `SEOData` from
  0.48.0).

In `blog.go` the conflict is the article data map: keep the project's keys and
add `"Path": path` and `"SEOData": b.seoData(post)`.

### 4. layout.html — and the language trap

The layout must resolve SEO **before** `<html>`, because the document language
now comes from it:

```gotemplate
{{define "layout"}}
{{$seo := seoData .Path .SEOData}}<!DOCTYPE html>
<html lang="{{or $seo.lang "es"}}">
...
	<title>{{or $seo.title .Title}}</title>
	{{$seo.tags}}
	{{with faviconUrl}}<link rel="icon" href="{{.}}">{{end}}
```

**A `lang` fallback in the template does not protect you.** `seo.lang()`
already substitutes `"en"` when the CMS field is empty, so `$seo.lang` is never
empty and `or` never reaches your fallback. A Spanish site silently becomes
`lang="en"`.

Set the language as content instead, once, before you look at the page:

```bash
docker exec -w /var/www/html <project>-cms php -r '
define("APP_CLI", true); require "bootstrap.php"; $app = Cockpit::instance();
$app->helper("webapp")->ensureModels(true);
$c = $app->module("content"); $i = $c->item("webapp", []) ?: [];
$i["language"] = "es"; $c->saveItem("webapp", $i);'
```

That snippet also creates the `webapp` and `seoPages` models, which otherwise
wait for the first admin page load.

### 5. The seo.html component becomes a no-op

Pages that call `{{template "seo" .Meta}}` from their `head` block keep
compiling and now render nothing — the layout's `$seo.tags` does the work
instead. Update `blog.go` (step 3) **in the same change**, or blog posts lose
their meta tags entirely: the component stops emitting before the new pipeline
starts feeding.

### 6. What stays 404 on purpose

`/sitemap.xml` and `/llms.txt` return 404 until the singleton has a **Site
URL** and an **LLM Text**. Canonical and `og:url` are omitted for the same
reason. None of them falls back to the request host: behind a proxy or on a
preview domain that publishes the wrong origin, which is worse than publishing
nothing.

### 7. Update the manifest by hand

Files brought to the template version get the new hash and `0.48.0`. **Files
merged by hand keep their old hash**, so `sync` keeps seeing them as drifted
and never overwrites the merge. Setting the merged file's current hash would
tell `sync` the file is untouched and hand it the next overwrite.

Drop the six removed addons from the manifest and add the `Webapp` files.

### 8. Content written from the CLI is a draft

`saveItem()` stores `_state: 0` unless you say otherwise, and Cockpit's read
API only ever serves published entries. A `seoPages` row loaded this way is
invisible to the app: the page silently falls back to the site-wide defaults
and shows the home page's title on every route. Set `_state = 1` explicitly:

```php
foreach ($c->items("seoPages", ["limit" => 50]) as $it) { $it["_state"] = 1; $c->saveItem("seoPages", $it); }
```

### 9. Watch for components the project already owns

Copying a component from the templates over one the project wrote is the
easiest way to break a build. On avanxo-dev the project had its own
`components/analytics.html` defining `{{define "analytics"}}` — an event
listener unrelated to the Analytics addon — and every page called it.
Overwriting it with the addon's version (which defines `analytics-head` and
`analytics-body`) turned every page into `no such template "analytics"` at
startup. Check `git show HEAD:<file>` before copying, and when both are needed,
keep both defines in one file.

The same applies to Go: this project's `cms.Client.Singleton` returns
`(Content, error)` rather than `Content`, and its `Cache.Purge` deliberately
keeps stale copies. Adapt the incoming code to the project, not the reverse.

### 10. A project with no manifest

Projects scaffolded before `.gosite/manifest.tsv` existed have no drift signal
at all. `gosite addons list <project>` adopts one from the current files on its
first run, writing nothing else — do that first, but understand what it means:
the baseline is the project *as it is today*, so every local edit is recorded as
if gosite had written it. Find the real base version by diffing candidate tags:

```bash
for t in $(git -C <gosite> tag --sort=-v:refname); do
  n=$(git -C <gosite> show "$t:src/templates/internal/views/render.go" 2>/dev/null \
      | sed -e "s|__MODULE__|$MODULE|g" | diff - <project>/internal/views/render.go | grep -c '^[<>]')
  echo "$t $n"
done | sort -k2 -n | head
```

`gosite addons add` also refuses with a precise list of what the project is
missing — that list is the migration's work order, and it is more reliable than
reading the diff.

## → 0.49.12 — unique service names in production

`docker-compose.prod.yml` used to name its services `app`, `cms`, `mongo` and
`redis`. Coolify deploys stacks onto a **shared predefined network**, so a
second stack - a QA copy beside production, or another project - registers the
same names. DNS then round-robins between them and the application
authenticates against the wrong stack's CMS, which surfaces as
`412 {"error":"Authentication failed"}` on some requests and not others. The
site half works, which is the worst way for this to present.

Every service is now named `<project>-prod-<role>`, and the internal URLs
(`COCKPIT_URL`, `APP_URL`, `REDIS_URL`, `MONGO_HOST`) point at those names.
Apply the same rename to any project deployed this way, and redeploy - the
containers are recreated.

**Local development is deliberately different.** `docker-compose.yml` keeps the
service names `app` and `cms`, because `gosite logs <project> app` passes them
straight to compose, and avoids the collision by setting `container_name` and
naming the container in its internal URLs. Do not make one file match the
other.

## → 0.52.0 — production uses the shared MongoDB and Redis

`docker-compose.prod.yml` no longer defines `<project>-prod-mongo` and
`<project>-prod-redis`, and the `mongo-data` and `redis-data` volumes are gone
with them. `MONGO_HOST`, `REDIS_URL` and `COCKPIT_MEMORY_SERVER` come from the
environment instead.

**Check what the project actually deployed before changing anything.** Most
projects never used the self-hosted stack - they were edited to point at shared
servers long ago, and for those this is a no-op:

```bash
grep -nE 'prod-mongo|prod-redis|mongo-data|redis-data' <project>/docker-compose.prod.yml
```

No output means the project is already on shared services. Take the new
template's wording if you like, but nothing has to move.

If it does print something, the deployed stack is holding live data in its own
volumes, and **the compose change alone deletes access to it**. Dump and restore
before you redeploy, not after:

```bash
docker exec <stack>-prod-mongo mongodump --archive > prod.archive
mongorestore --uri "mongodb://<user>:<pass>@<shared-host>:27017" \
  --archive < prod.archive --nsFrom '<olddb>.*' --nsTo '<newdb>.*'
```

Redis needs nothing carried over - it holds only the rendered page cache, which
rebuilds on the first request - but the new `REDIS_URL` **must** use a database
index no other environment uses. The cache keys are compiled in and carry the
project name, never the environment, so production and QA on one index serve
each other's HTML.

Set `MONGO_DB` per environment for the same reason, and one more:
`cockpit/config.php` uses it as the key prefix for Cockpit's app memory, which
holds the API key registry the `/api/*` gate reads. Two environments sharing it
means rotating one's `COCKPIT_API_TOKEN` silently breaks the other.

## → 0.53.0 — cookie consent gates the analytics tags

Only projects with the `Analytics` addon are affected. For everything else this
release changes nothing.

**Read this first: after the upgrade the site tracks nobody until you configure
the banner.** That is the intended behaviour, not a regression. The tags shipped
in 0.46.0 loaded unconditionally; they now load only for a visitor who agreed to
their category, and with no banner there is nothing to agree to.

### 1. The application half

Four new files, none of which can conflict:

```bash
G=<gosite> ; P=<project>
MODULE=$(head -1 $P/go.mod | cut -d" " -f2)

cp $G/src/templates/static/js/analytics/consent.js       $P/static/js/analytics/
mkdir -p $P/static/css
cp $G/src/templates/static/css/consent.css               $P/static/css/
cp $G/src/templates/internal/analytics/consent.go        $P/internal/analytics/
cp $G/src/templates/flavors/<flavor>/internal/views/components/consent.html \
   $P/internal/views/components/

sed -i "" "s|__MODULE__|$MODULE|g" $P/internal/analytics/consent.go
```

`<flavor>` is `tailwind` or `plain`; the two consent components are identical
today, but take the one matching the project so a later divergence lands
correctly.

**Do not skip the `sed`.** `consent.go` ships with the `__MODULE__` placeholder
and the build fails on it - which is the good outcome. The silent version of
this mistake is forgetting the file entirely: the project still compiles, still
serves pages, and has no gate.

Then three edited files. `internal/analytics/analytics.go` gains the `Category`
passthrough, `internal/views/render.go` gains the `Consent` type, the
`WithConsent` option and the `consentSettings` function, and
`internal/handlers/purge.go` gains `analyticsConsent` to `siteWideModels`.
`render.go` is one of the files projects customise, so merge it against the
project's recorded version the way section 3 of the 0.48.0 migration describes.

`internal/views/layout.html` and `internal/views/components/analytics.html` are
also customised in most projects, so merge rather than overwrite. Two things
must be true in the merged layout:

- `{{template "consent-head" .}}` appears **before**
  `{{template "analytics-head" .}}`. The gate reads its cookie synchronously,
  and loading it second leaves a window where the banner flashes at a visitor
  who already decided.
- `{{template "consent-link" .}}` appears somewhere in the body, or the site's
  own footer carries an element with `data-consent-open`. Without one of the
  two, a visitor cannot withdraw, and withdrawing has to be as easy as
  consenting.

`internal/app/app.go` gains one line, `views.WithConsent(...)`, next to
`views.WithIntegrations(...)`. A project that has customised `app.go` keeps
compiling without it — and silently has no banner, so check for it rather than
trusting the build.

### 2. The CMS half

Replace the addon directory and rebuild the image - addons are baked in, so a
restart is not enough:

```bash
rm -rf $P/cockpit/addons/Analytics
cp -R $G/src/addons/Analytics $P/cockpit/addons/Analytics
gosite stop <project> && gosite start <project>   # rebuilds both images
```

Then open the admin once. `ensureModels()` creates `analyticsConsent` and adds
the consent `category` field to the existing `analyticsIntegrations` model. Both
are visible on the **Analytics** screen, which now leads with the consent state.

### 3. Configure it, or the site stays silent

**Analytics → Set up the banner.** The singleton arrives already filled in, in
Spanish, and switched off, so the minimum is to tick **Ask for consent**. Read
the wording first and adjust it to the site's voice.

Two fields are deliberately left empty and both are worth a moment:

- **the privacy policy link.** Nothing can invent it, and with it empty no link
  is shown — which most regulators expect you to have.
- **`copyVersion`** is seeded with the date the singleton was created. It is
  stored with each visitor's choice so you can tell later which wording they
  agreed to. Change it when the meaning of the text changes, not for a typo; it
  does not re-ask anybody.

Then look at the **Needs consent** column. Google Tag Manager defaults to
`marketing`, which is the safer reading rather than a fact about your container.
If yours holds analytics tags only, set that entry's `category` to `analytics`
so the banner asks for less.

### 4. Verify

The body-identical rule below does **not** hold for this upgrade, and that is
the one exception in this file. Enabling consent adds a stylesheet, a JSON block
and a script to the head, and the reopen control to the body. What to check
instead, with the network panel open on a fresh profile:

1. Before touching the banner, **no request to any provider or provider CDN**.
   Not a deferred one, none. This is the whole guarantee.
2. Accept, and the provider's own requests appear.
3. Reload. No banner, and tracking resumes immediately.
4. Reopen the preferences, refuse, and confirm the page reloads and the requests
   stop.

A script tag being present proves nothing here, exactly as it proved nothing in
0.46.0.

## → 0.53.1 — Coolify domains, the MinIO image, QA's Redis database

**Production and QA composes.** If a project took the 0.51.0 compose, check
both Traefik rules and the app's environment:

```bash
grep -nE 'SERVICE_FQDN_(APP|CMS):\?|^\s+- SERVICE_FQDN_' <project>/docker-compose.prod.yml <project>/docker-compose.qa.yml
```

Any match has to go: make the rule a bare `Host(`${SERVICE_FQDN_APP}`)` and
delete the `- SERVICE_FQDN_APP` line. Coolify only recognises its magic
variables in that exact form, so the domain does not resolve otherwise.

**QA.** `REDIS_URL` must not use database 1. See "QA's REDIS_URL must never use
database 1" above.

**Local infra.** Nothing to do in projects. Run `gosite infra up` once; it
recreates MinIO on `coollabsio/minio` with the same volume and credentials.

## → 0.55.0 — SMTP for the CMS, Commerce (preview)

Nothing is required. Both changes are opt-in.

**SMTP (for any site using Forms `notify`).** Without it, form e-mails never
arrive. Thin sites get the configuration on the next `gosite generate`
(`cockpit/config.core.php` and the three composes). Legacy sites merge it by
hand: the `mailer` block in `cockpit/config.php` and the `SMTP_*` lines on the
CMS service of each compose. Then set at least `SMTP_HOST`, `SMTP_USER`,
`SMTP_PASSWORD` and `SMTP_FROM` in `.env` and in Coolify, and submit a form to
check that the e-mail arrives. A QA stack that uses production's credentials
sends real e-mail.

**Commerce.** Thin sites only, through `gosite addons add Commerce <site>`. See
the README before using it in production.

## → 0.56.0 — Commerce: product images in the bucket, the Admin on shop.<domain>

Only for sites with the Commerce addon; the others regenerate byte-identical.

1. Move `core:` in `gosite.yml` and the core in `go.mod` to 0.56.0,
   `go mod tidy`, `gosite generate`, `gosite restart <site> --build`.
2. **Images.** Medusa now reads the same `S3_*` variables as the CMS and
   uploads to `<S3_PREFIX>/medusa/` in that bucket. Nothing to set in dev
   (the `.env` already has them) or in Coolify (the CMS already needs them).
   Images uploaded **before** 0.56.0 were stored inside the Medusa container
   and are gone after the restart: upload them again from the Admin.
3. **The Admin in QA and prod.** In each Coolify resource, give the Medusa
   service its domain through `SERVICE_FQDN_SHOP` (e.g. `shop.<domain>`, QA
   `shop.qa.<domain>`) and point DNS at it. Only `/app`, `/admin`, `/auth` and
   `/hooks` are routed. Wompi's webhook URL becomes
   `https://shop.<domain>/hooks/payment/wompi_wompi`.
4. A site that added its own `shop.` router in `docker-compose.override.yml`
   keeps it for dev (gosite still routes the Admin only in QA and prod).
5. Check: upload an image in `https://shop.<domain>/app` and open its URL; it
   must start with `S3_PUBLIC_URL`, not `localhost:9000`.

---

## → 0.57.0 — agent context

For thin and legacy sites alike. No runtime file changes: the app code, the
compose files and the Dockerfiles stay as they are, so rollback is reverting
the commit.

Claude Code loads `CLAUDE.md` on every turn, and through it `AGENTS.md`; OpenCode
and omp load `AGENTS.md` on every turn. `MEMORY.md` was loaded by none of them.
A plain rename of a long file would therefore add all of it to every turn and
raise token use. The split below keeps `AGENTS.md` under 80 lines and leaves the
rest in `ARCHITECTURE.md`, which the assistant reads on demand.

1. **Rename.** `git mv MEMORY.md AGENTS.md`.
2. **Split.** Keep in `AGENTS.md`: the title, what the project is, the facts
   table, the reading order, the rules that are easy to get wrong (one line
   each), and the pointers. Move everything else into
   `ARCHITECTURE.md` under its own headings. A rule's detail and examples move
   with the rule; the rule itself stays as one line. Add a pointer line for each
   moved section to `AGENTS.md`, in the form `Details: ARCHITECTURE.md § <heading>`.
   Create `ARCHITECTURE.md` if the site has none. Change no other file.
   Check: `wc -l AGENTS.md` prints fewer than 80.
3. **Claude shim.** Add `CLAUDE.md` with one line: `@AGENTS.md`.
4. **Check.** Run `gosite docs` inside the site: it must list the topics. Then
   run `gosite docs medusa-admin-api` and check that a note prints.
5. **Rollback.** Revert the commit. Nothing that runs was touched.

## → 0.65.0 — Forms webhook format

Nothing is required. Every form keeps the `json` body it sends today.

**Thin sites.** Move `core:` in `gosite.yml` and the core in `go.mod` to
0.65.0, `go mod tidy`, `gosite generate`, `gosite restart <site> --build`.
`cockpit/config.core.php` and the three composes gain the `FORMS_WEBHOOK_*`
lines.

**Legacy sites.** Copy `src/addons/Forms/` over `cockpit/addons/Forms/`, then
merge by hand: the three `webhook*` keys under `forms` in `cockpit/config.php`
and the `FORMS_WEBHOOK_*` lines on the CMS service of each compose. Rebuild the
CMS image (`docker compose up -d --build cms`): the addons are baked into it.

**Then, on every site.** The first CMS request after the deploy adds
`webhookFormat` to the Form settings model. To send a form to Mattermost, either
set `webhook` and `webhookFormat: mattermost` on that form in **Content → Form
settings**, or set `FORMS_WEBHOOK_URL` and `FORMS_WEBHOOK_FORMAT=mattermost` in
`.env` and Coolify for every form at once. Submit a form and check that the
message reaches the channel: a mismatch only shows as a log line in the CMS.
The URL is a bearer credential; keep it out of the repository.

---

### Verify before you call it done

Capture the site **before** touching it, then diff:

```bash
curl -sS https://<site>/ > before.html   # and the blog index, and one article
# ... upgrade ...
diff <(sed -n '/<body/,/<\/body>/p' before.html) <(sed -n '/<body/,/<\/body>/p' after.html)
```

The body must be **byte-identical**. The head must only gain tags. Compare
the body ignoring blank lines - template comments and `{{if}}` guards leave
whitespace that does not render. On aga-growth-dev this caught three regressions that the build and the test
suite did not: `lang="es"` becoming `en`, blog posts losing `og:type="article"`,
and `og:image` built without a separator. On avanxo-dev it caught two more: a
`robots.txt` that lost its `Sitemap:` line, and every solution page serving the
home page's title because the `seoPages` rows were still drafts.

A project that already has hand-written SEO needs its values **moved into the
CMS**, not just the pipeline swapped underneath them. Read the titles,
descriptions and canonicals out of the Go registry, write them to `seoPages`,
publish them, and only then compare.

In the 0.53.0 rollout the body diff caught the duplicated consent button on
aga-growth-dev, which the build, `go vet` and every test package passed.

## → 0.65.3 — S3 uploads are private by default

Uploads to S3 no longer send a public-read ACL unless you ask for it. The old
default sent `public-read`, which fails with `AccessControlListNotSupported` on
buckets where ACLs are disabled ("Bucket owner enforced"): the upload then
reported success with no asset stored.

**Nothing to change if your bucket serves objects through a bucket policy or
a CDN.** New uploads are private objects and work on any bucket.

**If your site links S3 objects directly and relies on public-read**, set
`S3_ACL=true` in the deployment's environment (Coolify), then restart. Objects
already uploaded keep their ACL; only new uploads change.

Thin sites: `cockpit/config.core.php` changes with `gosite generate`. Legacy
sites: copy the `visibility` line in `cockpit/config.php`. `S3_ACL` also
accepts `yes`, `1` and `on`, in any letter case.

## → 0.65.5 — Cache keys carry the environment

The page, blog, SEO and purge cache keys now include `APP_ENV`:
`<project>:<env>:cache:` instead of `<project>:cache:`. Production and QA that
share one Redis no longer read or purge each other's pages.

**The cache rebuilds on its own.** After the deploy, the first request to each
page renders it again. Nothing is lost.

**App state does not move.** Keys under `<project>:app:` keep their names, so
votes, limits and other state are untouched.

**Set `APP_ENV` in every deployment.** With `APP_ENV` empty the keys keep the
old prefix, so nothing breaks, but production and QA still share keys. Use
`production` and `qa` (or `development` locally).

Thin sites: the change comes from the core upgrade; `gosite generate` is not
needed.

### Legacy sites: port the prefix by hand

A legacy site has no core module in `go.mod`, and `src/templates/internal/`
did not change in this release, so a merge brings nothing. `CacheKeyPrefix()`
exists only in `core/internal/config`. The legacy template also writes its
prefixes in several places, so the port is more than one line:

| Key | Where the legacy template builds it |
| --- | --- |
| site-wide purge | `internal/handlers/handlers.go` (`cacheKeyPrefix = "<project>:"`), used by `internal/handlers/purge.go` |
| home page | `internal/handlers/home.go` (`homeCacheKey`); other pages have their own constants |
| SEO | `internal/seo/seo.go` (`cacheKeyPrefix = "<project>:seo:"`) |
| blog | `internal/blog/blog.go` (`keyPrefix()` returns `"<project>:blog:"`) |

Sites often have more call sites than these (one site had 14). Search for the
project name in string literals under `internal/`.

1. **Add the prefix to `internal/config`.** `Environment` already reads
   `APP_ENV`. The legacy `Config` has no project field; the scaffold wrote the
   project name as a literal, so use the same literal the constants have:

   ```go
   // project is the name every Redis key of this site starts with.
   const project = "my-site"

   // CacheKeyPrefix namespaces every cache key by project and environment.
   // With APP_ENV empty it is the project-only prefix, so keys keep their
   // current names until APP_ENV is set.
   func (c Config) CacheKeyPrefix() string {
   	if c.Environment == "" {
   		return project + ":"
   	}
   	return project + ":" + c.Environment + ":"
   }
   ```

   Legacy keys have no `cache:` segment, so this prefix is `<project>:` and not
   core's `<project>:cache:`. Use the same value the constants have today, or
   the first deploy without `APP_ENV` changes every key name.

2. **Build every page key from it.** Replace each constant with a function of
   the config, for example `cfg.CacheKeyPrefix() + "home_html"`, and pass
   `cfg.CacheKeyPrefix()` to `Cache.PurgeAll` in the purge handler.

3. **SEO and blog.** Their prefixes are package constants. Give `seo.New` an
   option (for example `WithCachePrefix(cfg.CacheKeyPrefix() + "seo:")`) and
   make the blog's `keyPrefix()` a method that reads the same prefix. Both
   must stay under the prefix `PurgeAll` sweeps, or a site-wide purge leaves
   them stale. `internal/seo/seo_test.go` reads the old `cacheKeyPrefix`
   constant (`TestCacheKeysArePrefixedPerProject`); point it at the
   resolver's prefix, or `go vet` fails.

4. **Look for Redis state with no project prefix.** Search for
   `Redis.(Set|Incr|SetNX|HSet)` outside `internal/cache` and `internal/seo`.
   Keys such as `scan:rate:<ip>` collide across sites and environments. Move
   them under `<project>-state:` with `RENAMENX` at startup, as in
   [Redis keys under the project prefix are wiped by every
   purge](#redis-keys-under-the-project-prefix-are-wiped-by-every-purge).

5. **Verify.** With `APP_ENV=qa`, load a page and check that its key starts
   with `<project>:qa:`. Then write a canary key under that prefix,
   `POST /cache/purge`, and check that the canary is gone and the production
   keys are still there. The QA `:stale` copies stay on purpose: the purge
   spares them, and they expire on their own.

## → 0.68.1 — Forms: the Mattermost wording is the site's

Only for sites that send forms to Mattermost (`webhookFormat: mattermost`).
Before, every message was signed `BA-POW!` with an orange bar. After the
upgrade the footer is the date only and the bar is neutral, until you set:

```php
'forms' => [
    'webhookSiteName' => 'Aldu Dotaciones',      // footer: "Aldu Dotaciones · 2026-11-16 10:20"
    'webhookHeading'  => 'Nuevo envío: **{form}**', // default: New **{form}** submission
    'webhookColor'    => '#0055AA',              // optional
],
```

These are wording, not secrets, and are the same in every environment, so they
live in the config file, not in `.env`.

**Thin sites.** Set them in `cockpit/config.local.php` (never rewritten by
`gosite generate`). Move `core:` in `gosite.yml` and the core in `go.mod` to
0.68.1, `go mod tidy`, `gosite generate`, and rebuild the CMS image: the
addons come from `core/v0.68.1`.

**Legacy sites.** Copy `src/addons/Forms/` over `cockpit/addons/Forms/` (a
site that patched the footer by hand, such as lnequipos-v2, drops its patch),
add the keys to the `forms` block of `cockpit/config.php`, and rebuild the CMS
image.

**Then.** Submit a form and check the message in the channel.

## → 0.69.0 — Thin sites declare their own environment variables

Thin sites only. Legacy sites keep editing their compose files.

**Before you regenerate, list what the site added by hand.** `gosite generate`
rewrites the compose files: any line a site added to them is deleted, also in
production. Compare the variable names in each compose with what the template
gives, for example:

```bash
names(){ grep -oE '^ +(- )?[A-Z_][A-Z0-9_]*[=:]' | sed -E 's/^ +(- )?//; s/[=:]$//' | sort -u; }
cp -R my-site /tmp/regen && (cd /tmp/regen && gosite generate)
comm -23 <(names < my-site/docker-compose.prod.yml) <(names < /tmp/regen/docker-compose.prod.yml)
```

Every name that comes out is lost on regenerate. Then:

1. Variables the app reads: list them under `app_env:` in `gosite.yml`.
2. `MEDUSA_DB_NAME` / `MEDUSA_DB_USER` (Commerce): nothing to do, the template
   has them now, with the same `medusa` default.
3. Anything else (another service, a label, an image): it belongs in gosite.
   Open an issue before regenerating.

Move `core:` in `gosite.yml` and the core in `go.mod` to 0.69.0,
`go mod tidy`, `gosite generate`, run the comparison again (it must print
nothing), and rebuild. In Coolify, check that each `app_env` variable is still
set: it is the same value as before, now named by the generated file.

## → 0.70.0 — Cockpit has no sec-key fallback

The CMS config no longer has a fallback for `COCKPIT_SEC_KEY`. Before, the
line was `'sec-key' => getenv('COCKPIT_SEC_KEY') ?: '<fallback>'`, and the
fallback was the public template placeholder or the site's real key written
into a committed file. A deployment without the variable silently used it.
Now a CMS without the variable answers 503 to every request, and its log says
`gosite: COCKPIT_SEC_KEY is not set`.

**Order matters: set the variable first, then deploy.**

1. Run `gosite doctor`. Each project with a fallback shows a `sec-key
   fallback` finding: either "the public template placeholder" or "a key
   written in the file". The value is never printed.
2. In every deployment (Coolify production and QA) check that
   `COCKPIT_SEC_KEY` is set and is not empty. A site that ran without it was
   using the fallback. If the fallback was a key written in the file, you may
   use that value to keep the current sessions; then change it soon, because
   it is in the site's repository history.
3. Locally, check that `.env` has `COCKPIT_SEC_KEY`. `gosite doctor` reports a
   `.env` without it. To create one: `openssl rand -hex 32`.
4. Change the config:
   - **Thin sites:** update gosite to 0.70.0 and run `gosite generate`. The
     new `cockpit/config.core.php` has no key in it. The core module did not
     change.
   - **Legacy sites:** copy the `gosite_sec_key()` function from
     `src/templates/cockpit/config.php` into the site's `cockpit/config.php`,
     next to `gosite_env_flag()`, and replace the sec-key line with
     `'sec-key' => gosite_sec_key(),`. Copy the function as it is: the
     placeholder inside it is split on purpose, so a template render does not
     replace it.
5. Commit the config change. The old key stays in the repository history;
   step 2 is what makes it harmless.

A `sec-key` in a thin site's `config.local.php` does not help: the core
config stops before `config.local.php` is read. The key comes only from the
environment.

## → 0.70.1 — Commerce: the first admin's password

`COMMERCE_ADMIN_PASSWORD` now reaches Medusa in every environment. Thin sites
with Commerce: run `gosite generate`. Sites without Commerce generate the same
files as before.

- A new store: set `COMMERCE_ADMIN_PASSWORD` in Coolify before the first
  start, log in, and change the password.
- A store that already has its admin: nothing changes. The seed never resets
  an existing admin, so the variable does not recover a lost password. See
  `gosite docs medusa-admin-api` (The first admin login).

## → 0.71.0 — Page cache keys normalize the query

Core now builds the page cache key from the path and a normalized query, and
writes the 24-hour stale copy only for a URL with no query left. See
`gosite docs redis-page-cache-memory` for the key table.

**Thin sites:** move `core:` in `gosite.yml` and the core in `go.mod` to
0.71.0, `go mod tidy`, rebuild. `gosite generate` is not needed for this
change. After the deploy:

- Keys of URLs without a query keep their names. Query keys get new names; the
  old ones expire on their own (10 minutes fresh, 24 hours stale). To free the
  memory sooner, see "See what fills it" in the note.
- If the site's own `build` function reads a tracking parameter (`utm_*`,
  `gclid`, ...), that value is no longer part of the key: the first visitor's
  page is served to the rest. Read it in the browser instead.

**Production Redis:** gosite does not configure it. Check that it has
`maxmemory` and `volatile-lru`, as the note says. Without `maxmemory`, the
eviction policy never applies.

**Local:** run `gosite infra up` once to apply the memory limit. The data
volume is kept. To change the limit: `GOSITE_REDIS_MAXMEMORY=2gb gosite infra
up`.

**Legacy sites** do not get this change: their cache code is a copy in the
site. Until they move to the core module (#49), port it by hand or limit query
caching in the site.

## → 0.72.0 — gosite upgrade

From this version on, a thin site is upgraded with `gosite upgrade <site>`
(after `gosite update`). See the top of this file.

The upgrade to 0.72.0 itself changes one line in the local
`docker-compose.yml`: the CMS `gosite-addons` context becomes
`${GOSITE_ADDONS_DIR}` instead of the path of your gosite installation.
Nothing to do when you use `gosite start`, `restart` or `logs`. A `docker
compose` command run by hand on that file needs
`export GOSITE_ADDONS_DIR=<gosite installation>/src/addons` first, or it stops
with a message that names the variable. QA and production composes are not
affected.

Legacy sites: nothing changes.

## → 0.73.0 — the site's own Cockpit addons

A thin site can keep Cockpit addons of its own in `cockpit/site-addons/<Name>/`
(for example, addons that only install content models). `gosite generate`
copies that folder into the CMS image and never writes in it. A site addon
with the name of a gosite addon stops `generate` and `upgrade`.

**Thin sites:** `gosite upgrade <site>`. A site without `cockpit/site-addons/`
generates the same files as with 0.72.0.

`gosite generate` now exits non-zero when one of its checks of `gosite.yml`
fails (for example Commerce without `commerce_region`). Before, it printed the
error and exited 0. A script that runs `generate` sees the failure now.

Legacy sites: nothing changes.

## → 0.74.0 — site template functions

Core gains `gosite.WithFuncs(template.FuncMap)`. Nothing changes for a site
that does not use it.

**Thin sites:** `gosite upgrade <site>`. A site that calls its own template
functions passes the same map to `gositetest.CheckTheme(t, theme(),
gositetest.WithFuncs(funcs))` in its theme test.

Legacy sites: nothing changes.

## → 0.75.0 — Forms: update, field choices, reCAPTCHA

The Forms addon gains `PATCH /api/forms/submissions/{id}`, `fieldOptions` with
`GET /api/forms/settings/{form}`, and reCAPTCHA v3 for forms that ask for it.
Submit now returns the entry's `_id`. Nothing changes for a form whose
`formSettings` does not set `recaptchaMinScore`.

**Thin sites:** `gosite upgrade <site>`. The composes gain an optional
`RECAPTCHA_SECRET_KEY` on the CMS service. The `formSettings` model gets its
three new fields the first time the CMS loads the new addon.

To verify reCAPTCHA on a form:
1. Set `RECAPTCHA_SECRET_KEY` on the CMS in each environment (Coolify), not
   on the app.
2. In Content > Form settings, set `recaptchaMinScore` (for example `0.5`) and
   `recaptchaActions` (the actions the site's pages use).
3. Send the token from the site: `cms.Submission.Recaptcha` in Go, or the
   `recaptcha` object in the JSON body.

A site that wrote `formSubmissions` through the content API moves to
`UpdateSubmission`.

**Legacy sites:**
- Replace `cockpit/addons/Forms` with `src/addons/Forms` of this version.
- Add the `recaptchaSecret` line to the `forms` block of `cockpit/config.php`,
  as in `src/templates/cockpit/config.php`.
- Add `RECAPTCHA_SECRET_KEY` to the CMS service of each compose, only if a form
  will use it.

## → 0.75.1 — QA password, SITE_URL

**Thin sites:** `gosite upgrade <site>`. After the deploy:

- **QA:** the app now reads `HTTP_BASIC_CREDENTIALS`. If QA's Coolify
  environment sets it, QA starts asking for that password and answers with
  `X-Robots-Tag: noindex`. Before, it was public and indexable. If QA should
  be public, leave the variable empty.
- **QA and production:** set `SITE_URL` (for example `https://example.com`) so
  the blog's canonical and `og:image` URLs are absolute.
- A site that listed `HTTP_BASIC_CREDENTIALS` or `SITE_URL` under `app_env`
  removes it there: `generate` stops on a variable the app service already
  sets.

Legacy sites: nothing changes.

## → 0.75.2 — gosite.yml readable in the app image

**Thin sites:** `gosite upgrade <site>`. The app's `deploy/Dockerfile` copies
`gosite.yml` with mode 0644, so a production image built on a machine where
the file is 0600 starts. Coolify builds from a git checkout and was not
affected.

Legacy sites: nothing changes.

## → 0.75.4 — S3_PREFIX in image URLs

**Thin sites:** `gosite upgrade <site>`. The app, the CMS and Medusa link
files from `S3_PUBLIC_URL` + `S3_PREFIX`. Both forms of `S3_PUBLIC_URL` work:
`https://cdn.example.com` and `https://cdn.example.com/<prefix>`. Purge the
site's cache after the deploy.

- **A CDN whose origin path already is the prefix** (CloudFront "Origin path"
  `/prod`): CMS images would now get the prefix twice. Remove the origin path.
- **A bucket with the same name as the prefix**, in a path-style URL
  (`https://host/prod` with `S3_PREFIX=prod`): the bucket's name is taken for
  the prefix. Use `https://host/prod/prod`.
- Medusa stores each product image's full URL when it is uploaded. Images
  uploaded with a wrong `S3_PUBLIC_URL` keep the wrong URL: upload them again.

Legacy sites: nothing changes in the app or the CMS.
