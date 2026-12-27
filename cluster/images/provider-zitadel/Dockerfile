# The provider is a static binary. The image contains the CA certificates and
# nothing else: no shell, no package manager and no Terraform.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5

ARG TARGETOS
ARG TARGETARCH

COPY --chmod=0755 "bin/${TARGETOS}_${TARGETARCH}/provider" /usr/local/bin/provider

USER 65532:65532
# Metrics and health probes.
EXPOSE 8080 8081

ENTRYPOINT ["/usr/local/bin/provider"]
