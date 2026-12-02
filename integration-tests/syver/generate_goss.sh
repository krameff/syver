#!/usr/bin/env bash

SCRIPT_DIR=$(readlink -f $(dirname $0))

OS=$1
ARCH=$2
[[ $3 == "-q" ]] && args=("--exclude-attr" "*")

goss() {
  $SCRIPT_DIR/$OS/syver-linux-$ARCH -g $SCRIPT_DIR/${OS}/goss-generated-$ARCH.yaml "$@"
  # Validate that duplicates are ignored
  $SCRIPT_DIR/$OS/syver-linux-$ARCH -g $SCRIPT_DIR/${OS}/goss-generated-$ARCH.yaml "$@"
}

rm -f $SCRIPT_DIR/${OS}/goss*generated*-$ARCH.yaml

for x in /etc/passwd /tmp/goss/foobar;do
  goss a "${args[@]}" file $x
done

[[ $OS == "rockylinux9" || $OS == "almalinux10" ]] && package="httpd" || package="apache2"
[[ $OS == "rockylinux9" || $OS == "almalinux10" ]] && user="apache" || user="www-data"
goss a "${args[@]}" package $package foobar vim-tiny

goss a "${args[@]}" addr --timeout 1s httpbin:80 httpbin:22

goss a "${args[@]}" addr --timeout 1s udp://127.0.0.1:8053

goss a "${args[@]}" port tcp:80 tcp6:80 9999

goss a "${args[@]}" service $package webservice

goss a "${args[@]}" user $user foobar

goss a "${args[@]}" group $user foobar

goss a "${args[@]}" command "echo 'hi'" foobar

goss a "${args[@]}" dns --timeout 1s --server 127.0.0.1:8053 CNAME:c.dnstest.io

goss a "${args[@]}" dns --timeout 1s --server 127.0.0.1:8053 MX:dnstest.io

goss a "${args[@]}" dns --timeout 1s --server 127.0.0.1:8053 NS:dnstest.io

goss a "${args[@]}" dns --timeout 1s --server 127.0.0.1:8053 PTR:54.243.154.1

goss a "${args[@]}" dns --timeout 1s --server 127.0.0.1:8053 SRV:_https._tcp.dnstest.io

goss a "${args[@]}" dns --timeout 1s --server 127.0.0.1:8053 TXT:txt._test.dnstest.io

goss a "${args[@]}" dns --timeout 1s --server 127.0.0.1:8053 CAA:dnstest.io

goss a "${args[@]}" dns --timeout 1s --server 127.0.0.1:8053 ip6.dnstest.io

goss a "${args[@]}" dns --timeout 1s localhost
# docker injects ::1 for localhost; podman does not -- strip it for consistency
sed -i '/^[[:space:]]*- ::1$/d' $SCRIPT_DIR/${OS}/goss-generated-$ARCH.yaml

goss a "${args[@]}" process $package foobar

goss a "${args[@]}" kernel-param kernel.ostype

goss a "${args[@]}" mount /dev
# Make tests consistent across different docker setups
sed -i '/- seclabel/d' $SCRIPT_DIR/${OS}/goss-generated-$ARCH.yaml
sed -i '/- size=/d' $SCRIPT_DIR/${OS}/goss-generated-$ARCH.yaml
sed -i '/- mode=/d' $SCRIPT_DIR/${OS}/goss-generated-$ARCH.yaml
sed -i '/- inode64/d' $SCRIPT_DIR/${OS}/goss-generated-$ARCH.yaml
sed -i '/- uid=/d' $SCRIPT_DIR/${OS}/goss-generated-$ARCH.yaml
sed -i '/- gid=/d' $SCRIPT_DIR/${OS}/goss-generated-$ARCH.yaml

# Both http adds target the local httpbin container test.sh starts on the
# same docker network, so the recorded status cannot drift with a third
# party's rate limiting (a public site answering 429 to CI runners).
goss a "${args[@]}" http http://httpbin/status/200

# Through tinyproxy, which every distro image runs on 127.0.0.1:8888.
goss a "${args[@]}" http http://httpbin/anything -x http://127.0.0.1:8888

# Auto-add
# Validate that empty configs don't get created
$SCRIPT_DIR/$OS/syver-linux-$ARCH -g $SCRIPT_DIR/${OS}/goss-aa-generated-$ARCH.yaml aa nosuchresource
if [[ -f $SCRIPT_DIR/${OS}/goss-aa-generated-$ARCH.yaml ]]
then
  echo "Error! Empty config file exists!" && exit 1
fi
$SCRIPT_DIR/$OS/syver-linux-$ARCH -g $SCRIPT_DIR/${OS}/goss-aa-generated-$ARCH.yaml aa $package
# Validate that duplicates are ignored
$SCRIPT_DIR/$OS/syver-linux-$ARCH -g $SCRIPT_DIR/${OS}/goss-aa-generated-$ARCH.yaml aa $package
# Validate that we can aa none existent resources without destroying the file
$SCRIPT_DIR/$OS/syver-linux-$ARCH -g $SCRIPT_DIR/${OS}/goss-aa-generated-$ARCH.yaml aa nosuchresource

if [[ ! -f $SCRIPT_DIR/${OS}/goss-aa-generated-$ARCH.yaml ]]
then
  echo "Error! Config file removed by aa!" && exit 1
fi
