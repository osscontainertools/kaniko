variable "BRANCH" {
  default = "Feature/Login"
}

variable "SLUG" {
  default = lower(replace(BRANCH, "/", "-"))
}

target "app" {
  destination = [format("registry.example.com/app:%s", SLUG)]
  build_arg   = { BRANCH = trimprefix(BRANCH, "Feature/") }
}
