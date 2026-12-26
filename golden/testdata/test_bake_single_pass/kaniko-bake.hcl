target "app" {
  target      = "app"
  destination = ["registry.example.com/app:latest"]
  build_arg   = { VARIANT = "app" }
}

target "debug" {
  target      = "app"
  destination = ["registry.example.com/app:debug"]
  build_arg   = { VARIANT = "debug" }
}
