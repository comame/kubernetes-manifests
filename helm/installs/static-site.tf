locals {
  static_sites = {
    registry-dashboard = {
      namespace              = "registry"
      static_image_reference = "registry.comame.dev/static-registry-dashboard:latest"
      repository             = "https://github.com/comame/registry-dashboard"
    }
  }
}

resource "helm_release" "static_site" {
  for_each = local.static_sites

  name             = each.key
  chart            = "${path.module}/../charts/static-site"
  namespace        = each.value.namespace
  create_namespace = false

  values = [
    yamlencode({
      nginxImage           = "nginx:1.31.10"
      appName              = each.key
      namespace            = each.value.namespace
      staticImageReference = each.value.static_image_reference
      repository           = each.value.repository
    })
  ]
}
