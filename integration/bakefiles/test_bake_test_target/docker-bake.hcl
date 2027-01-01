target "app" {
  context    = "."
  dockerfile = "Dockerfile"
  target     = "app"
}

target "worker" {
  context    = "."
  dockerfile = "Dockerfile"
  target     = "worker"
}
