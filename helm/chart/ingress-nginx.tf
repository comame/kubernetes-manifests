# TODO: ingress-nginx はアーカイブされているため、Traefix (Ingress), Envoy Gateway に移行していきたい

locals {
  controllers = {
    external = {
      controller_class        = "k8s.io/ingress-external"
      load_balancer_ip        = "192.168.0.200"
      external_traffic_policy = "Local"
    }
    internal = {
      controller_class        = "k8s.io/internal-ingress"
      load_balancer_ip        = "192.168.0.190"
      external_traffic_policy = "Cluster"
    }
  }
}

resource "helm_release" "ingress-nginx" {
  name       = "ingress-nginx-${each.key}"
  repository = "https://kubernetes.github.io/ingress-nginx"
  chart      = "ingress-nginx"
  version    = "4.15.1"

  namespace        = "ingress-nginx"
  create_namespace = false

  for_each = local.controllers

  values = [yamlencode({
    controller = {
      replicaCount = 1
      config = {
        "use-forwarded-headers" = "true"
      }
      ingressClass = each.key
      ingressClassResource = {
        name            = each.key
        enabled         = true
        default         = false
        controllerValue = each.value.controller_class
      }
      service = {
        type                  = "LoadBalancer"
        loadBalancerIP        = each.value.load_balancer_ip
        externalTrafficPolicy = each.value.external_traffic_policy
        ipFamilies            = ["IPv4"]
      }
    }
  })]
}
