FROM node:20@sha256:6a4de97365bb291992222c4f27cafc338773989712259e809632a873ff45a6ff AS build
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY tsconfig.json ./
COPY src ./src
RUN npm run build && mkdir -p /output/selfhost && npx --no-install headlamp-plugin extract . /output/selfhost

FROM alpine:3.22.0@sha256:8a1f59ffb675680d47db6337b49d22281a139e9d709335b492be023728e11715
COPY --from=build /output/ /plugins/
USER 10001:10001
CMD ["sh", "-c", "cp -R /plugins/. /headlamp/plugins/"]
