variable "BRANCH" {
  default = "Feature/Login"
}

variable "SLUG" {
  default = lower(replace(BRANCH, "/", "-"))
}

target "app" {
  target      = "app"
  destination = [format("registry.example.com/app:%s", SLUG)]
  build_arg = {
    BRANCH   = trimprefix(BRANCH, "Feature/")
    SAFE     = sanitize(BRANCH)
    DIGEST   = substr(sha256(BRANCH), 0, 12)
    DATE     = formattimestamp("YYYY-MM-DD", 1700000000)
    ID       = uuidv5("dns", "example.com")
    FALLBACK = try(lookup({}, "missing"), "none")
  }
}
