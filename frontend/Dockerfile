FROM node:22 AS build
WORKDIR /app

ARG VITE_APP_MODULE_CORE_API_PREFIX
ENV VITE_APP_MODULE_CORE_API_PREFIX=${VITE_APP_MODULE_CORE_API_PREFIX}

ARG VITE_APP_BACKEND_HOST
ENV VITE_APP_BACKEND_HOST=${VITE_APP_BACKEND_HOST}

ARG VITE_APP_APP_VERSION
ENV VITE_APP_APP_VERSION=${VITE_APP_APP_VERSION}

COPY package*.json ./
RUN npm install
COPY . .
RUN npm run build-only

FROM nginx:alpine
COPY --from=build /app/dist /usr/share/nginx/html
COPY nginx.conf /etc/nginx/conf.d/default.conf
EXPOSE 80
CMD ["nginx", "-g", "daemon off;"]