variable "RELEASE_BRANCH" {
  default = "Feature/Login"
}

target "app" {
  context    = "."
  dockerfile = "Dockerfile"
  args       = {
    SLUG     = lower(replace(RELEASE_BRANCH, "/", "-"))
    SAFE     = sanitize(RELEASE_BRANCH)
    DIGEST   = substr(sha256(RELEASE_BRANCH), 0, 12)
    ENCODED  = base64encode(md5(RELEASE_BRANCH))
    QUERY    = urlencode("a b&c")
    BASE     = basename("services/app/Dockerfile")
    DIR      = dirname("services/app/Dockerfile")
    POSITION = format("%d", indexof(["slim", "full"], "full"))
    ID       = uuidv5("dns", "example.com")
    FALLBACK = try(lookup({}, "missing"), "none")
    DATE     = formatdate("YYYY-MM-DD", "2023-11-14T22:13:20Z")
  }
}
