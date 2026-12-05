group "default" {
  targets = ["release"]
}

group "release" {
  targets = ["app", "tools"]
}

target "app" {
  context    = "."
  dockerfile = "Dockerfile"
  target     = "app"
}

target "tools" {
  context    = "."
  dockerfile = "Dockerfile"
  target     = "tools"
}

target "debug" {
  context    = "."
  dockerfile = "Dockerfile"
  target     = "app"
}
