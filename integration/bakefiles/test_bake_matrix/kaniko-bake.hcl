target "app" {
  name      = "app-${variant}"
  matrix    = { variant = ["slim", "full"] }
  target    = "app"
  build_arg = { VARIANT = variant }
}
