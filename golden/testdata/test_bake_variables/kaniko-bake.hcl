variable "REGISTRY" {
  default = "registry.example.com"
}

variable "IMAGE" {
  default = "${REGISTRY}/app"
}

variable "TAG" {
  default = "latest"
}

target "app" {
  target      = "app"
  destination = ["${IMAGE}:${TAG}"]
  build_arg   = { VERSION = TAG }
}
