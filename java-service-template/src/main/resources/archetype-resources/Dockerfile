FROM eclipse-temurin:25-jre
WORKDIR /app
COPY target/${artifactId}.jar app.jar
USER 65532:65532
EXPOSE 8080 8081
ENTRYPOINT ["java", "-XX:MaxRAMPercentage=75", "-jar", "/app/app.jar"]
