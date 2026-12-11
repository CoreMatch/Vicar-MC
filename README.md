# Vicar Minecraft

Build the status service with Go 1.26 and a C compiler.

```sh
go build -o vicar-mc ./cmd/vicar-mc
./vicar-mc config/mc.example.json
```

Build the optional Velocity chat integration with Maven.

```sh
mvn package
```

[Deployment and usage](https://wiki.mcnb.dev/deploy/vicar) · [Vicar API](https://github.com/CoreMatch/MC-Contract/blob/main/docs/api/openapi/vicar-v1.yaml)
