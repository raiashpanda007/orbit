#1 mDNS 
a. Support future interfaces .




#2 OS info
a. Support namespace 
b. Add CGroups


#3 Daemon -> create a namespace(unix) -> then system creates cgroup (yaml config) -> limit resource for main worker process -> project(application wise which means it can have multiple servers) -> create namespace(orbit namespace) -> then create cgroups for them . inside which pods will run that will be real application

Each orbit namespace will expose on port then each namespace will also have loadbalancer there ... than will project will have ports opening .. where user will expose it's ports .


rough idea.

#4 Finding — Go mDNS freeze on macOS (grandcat/zeroconf)
a. Symptom: service discovery returned nothing on Mac, worked in Docker.
b. Cause: the library sends each packet on every network interface through one shared socket. A Mac has ~17 interfaces; only Wi-Fi actually sends. The rest never send, so they never free buffer space. After ~18 packets the socket fills and everything freezes.
c. Workaround: use only interfaces that actually reach the network. When a bug shows up as an exact number, work out why it is that number.
d. Posted on LinkedIn: https://www.linkedin.com/feed/update/urn:li:activity:7532456301453488128/
e. GitHub issue: https://github.com/grandcat/zeroconf/issues/131



we have to support ... (configurable retry count to mark a device .. (non_resp -> to offline))
