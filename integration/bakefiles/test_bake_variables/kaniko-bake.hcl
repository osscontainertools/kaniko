variable "RELEASE_MAJOR" {
  default = "1.2"
}

variable "RELEASE_VERSION" {
  default = "${RELEASE_MAJOR}.3"
}

target "app" {
  build_arg = { VERSION = RELEASE_VERSION }
}
