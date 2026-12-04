target "app" {
  name      = "app-${variant}"
  matrix    = { variant = ["slim", "full"] }
  build_arg = { VARIANT = variant }
}
