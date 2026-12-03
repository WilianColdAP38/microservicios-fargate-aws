# Etapa 1: compilo con Maven (trae Java 21), así no dependo de lo que tenga instalado cada PC
FROM maven:3.9-eclipse-temurin-21 AS build
WORKDIR /app
COPY pom.xml .
COPY src ./src
RUN mvn -q package -DskipTests
# Etapa 2: solo el JRE y el .jar; Maven y sus descargas no suben a ECR
FROM eclipse-temurin:21-jre
WORKDIR /app
COPY --from=build /app/target/auth-api.jar .
EXPOSE 8001
CMD ["java", "-jar", "auth-api.jar"]
