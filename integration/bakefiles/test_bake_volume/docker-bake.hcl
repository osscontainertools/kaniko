group "default" {
  targets = ["first", "second"]
}

target "first" {
  context    = "."
  dockerfile = "Dockerfile"
  target     = "first"
}

target "second" {
  context    = "."
  dockerfile = "Dockerfile"
  target     = "second"
}
