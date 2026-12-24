target "app" {
  context    = "."
  dockerfile = "Dockerfile"
  target     = "app"
}

target "release" {
  context    = "."
  dockerfile = "Dockerfile"
}
