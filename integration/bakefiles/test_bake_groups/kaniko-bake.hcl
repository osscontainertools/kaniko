group "default" {
  targets = ["release"]
}

group "release" {
  targets = ["app", "tools"]
}

target "app" {
  target = "app"
}

target "tools" {}

target "debug" {
  target = "app"
}
