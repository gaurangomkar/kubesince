FROM gcr.io/distroless/static-debian12:nonroot
COPY kubesince /kubesince
USER nonroot:nonroot
ENTRYPOINT ["/kubesince"]
