target "app" {
  name       = "app-${variant}"
  matrix     = { variant = ["slim", "full"] }
  context    = "."
  dockerfile = "Dockerfile"
  target     = "app"
  args       = { VARIANT = variant }
}
