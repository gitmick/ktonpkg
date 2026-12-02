# java -jar (license-tool.jar is run so): hello.jar (Main-Class Hello, built --release 17 in the pinned
# amazoncorretto:21-alpine image, outside shell@1) prints its line; nomain.jar has no Main-Class (status 1)
{ java -jar hello.jar; echo "rc=$?"; java -jar nomain.jar 2>&1; echo "rc=$?"; } > "$1"
