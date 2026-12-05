resource "helm_release" "cert-manager" {
  name       = "cert-manager"
  repository = "https://charts.jetstack.io"
  chart      = "cert-manager"
  version    = "1.21.3"

  create_namespace = true
  namespace        = "cert-manager"

  values = [yamlencode({
    config = {
      gatewayAPI = {
        enabled = true
      }
    }
  })]

  set = [{
    name  = "crds.enabled"
    value = true
  }]

  depends_on = [helm_release.calico]
}
