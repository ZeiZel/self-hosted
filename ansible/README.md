# Ansible automation

- setup_host
- server
- docker
- pangolin
- kubespray
- apps
  - infrastructure
  - services
- backup

## Installation sequence

1. Install Proxmox on a local or remote server.
2. Upload the Ubuntu installation image to Proxmox.
3. Create the virtual machines and install Ubuntu on each one.
4. Configure Ethernet or Wi-Fi with Netplan. Route traffic through the Proxmox gateway.
5. Check connectivity from the host. For example, on the `192.168.100.0/24` network, use `192.168.100.102` for VM ID 102 if that address is available.
6. Set up Kubespray for the target machines.
7. Join the machines into one Kubernetes cluster.
8. Set up OpenEBS on a dedicated machine.
9. Install Velero for backups.
10. Create the namespaces and deploy Traefik and Pangolin.
11. Configure the remote VPS.
12. Deploy Pangolin on the VPS.
13. Check the tunnel between the server and the VPS.
