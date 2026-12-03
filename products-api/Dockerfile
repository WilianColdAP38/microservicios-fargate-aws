FROM node:22-alpine
WORKDIR /app
COPY package.json .
RUN npm install --omit=dev
# Copio solo los .js para que no se cuele un node_modules o un .db de mi PC
COPY server.js repositorio.js ./
EXPOSE 8003
CMD ["node", "server.js"]
