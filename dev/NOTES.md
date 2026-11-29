#1 mDNS 
a. Support future interfaces .




#2 OS info
a. Support namespace 
b. Add CGroups


#3 Daemon -> create a namespace(unix) -> then system creates cgroup (yaml config) -> limit resource for main worker process -> project(application wise which means it can have multiple servers) -> create namespace(orbit namespace) -> then create cgroups for them . inside which pods will run that will be real application

Each orbit namespace will expose on port then each namespace will also have loadbalancer there ... than will project will have ports opening .. where user will expose it's ports .


rough idea.
