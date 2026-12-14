variable "RELEASE_MAJOR" {
  default = "1.2"
}

variable "RELEASE_VERSION" {
  default = "${RELEASE_MAJOR}.3"
}

target "app" {
  context    = "."
  dockerfile = "Dockerfile"
  args       = { VERSION = RELEASE_VERSION }
}
