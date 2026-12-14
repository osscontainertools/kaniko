variable "TAG" {
  default = "latest"
}

target "app" {
  name = "app-${variant}"
  matrix = {
    variant = ["slim", "full"]
  }
  destination = ["registry.example.com/app:${TAG}-${variant}"]
  build_arg   = { VARIANT = variant }
}

target "tools" {
  destination = ["registry.example.com/tools:${TAG}"]
}
