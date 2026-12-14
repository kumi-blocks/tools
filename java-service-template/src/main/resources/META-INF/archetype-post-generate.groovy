def project = new File(request.outputDirectory, request.artifactId)
def mvn = new File(System.getProperty("maven.home"), "bin/mvn").path
def format = new ProcessBuilder(mvn, "-B", "-q", "spotless:apply").directory(project).inheritIO().start()
if (format.waitFor() != 0) {
    throw new IllegalStateException("spotless:apply failed in " + project)
}
