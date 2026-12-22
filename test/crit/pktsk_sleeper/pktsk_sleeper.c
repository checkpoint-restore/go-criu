#define _GNU_SOURCE
#include <arpa/inet.h>
#include <linux/if_ether.h>
#include <linux/netlink.h>
#include <stdio.h>
#include <stdlib.h>
#include <sys/socket.h>
#include <sys/types.h>
#include <unistd.h>

int main(void)
{
	pid_t pid;
	int res = EXIT_FAILURE;
	int start_pipe[2];

	if (pipe(start_pipe)) {
		perror("pipe");
		return 1;
	}

	pid = fork();
	if (pid < 0) {
		perror("fork");
		return 1;
	}

	if (pid == 0) {
		int fd;
		struct sockaddr_nl addr = { .nl_family = AF_NETLINK };

		close(start_pipe[0]);

		if (setsid() < 0) {
			perror("setsid");
			goto child_out;
		}

		if (socket(AF_PACKET, SOCK_RAW, htons(ETH_P_ALL)) < 0) {
			perror("socket AF_PACKET");
			goto child_out;
		}

		if (socket(AF_NETLINK, SOCK_RAW, NETLINK_XFRM) < 0) {
			perror("socket AF_NETLINK");
			goto child_out;
		}

		fd = socket(AF_NETLINK, SOCK_RAW, NETLINK_ROUTE);
		if (fd < 0) {
			perror("socket NETLINK_ROUTE");
			goto child_out;
		}
		if (connect(fd, (struct sockaddr *)&addr, sizeof(addr)) < 0) {
			perror("connect");
			goto child_out;
		}

		close(STDIN_FILENO);
		close(STDOUT_FILENO);
		close(STDERR_FILENO);

		res = EXIT_SUCCESS;
		if (write(start_pipe[1], &res, sizeof(res)) != sizeof(res))
			_exit(1);
		close(start_pipe[1]);

		while (1)
			sleep(3600);

	child_out:
		if (write(start_pipe[1], &res, sizeof(res)) != sizeof(res))
			_exit(1);
		close(start_pipe[1]);
		_exit(1);
	}

	close(start_pipe[1]);
	if (read(start_pipe[0], &res, sizeof(res)) != sizeof(res))
		res = EXIT_FAILURE;
	close(start_pipe[0]);

	if (res == EXIT_SUCCESS)
		printf("%d\n", pid);

	return res;
}
