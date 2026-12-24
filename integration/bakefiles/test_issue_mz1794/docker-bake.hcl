target "app" {
  context    = "."
  dockerfile = "Dockerfile"
}

target "release" {
  context    = "."
  dockerfile = "Dockerfile"
}
