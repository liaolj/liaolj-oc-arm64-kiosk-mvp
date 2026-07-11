#ifndef __SPI_IO__
#define __SPI_IO__

#include <termios.h>
#include <ctype.h>
#include <stdio.h>
#include <stdbool.h>
#include <sys/time.h>
#include <time.h>
#include <sys/types.h>
#include <sys/stat.h>
#include <unistd.h>
#include <stdlib.h>
#include <errno.h>
#include <stdio.h>
#include <syslog.h>
#include <signal.h>
#include <string.h>
#include <fcntl.h>
#include <dirent.h>

#include <sys/types.h>
#include <sys/epoll.h>
#include <sys/inotify.h>
#include <sys/ipc.h>
#include <sys/shm.h>
#include <sys/socket.h>
#include <sys/ioctl.h>
#include <linux/serial.h>
#include <linux/sockios.h>

#include <netinet/in.h>
#include <netinet/ip.h>
#include <netinet/ip_icmp.h>
#include <netinet/tcp.h>
#include <arpa/inet.h>
#include <netdb.h>
#include <linux/spi/spidev.h>

typedef struct modbus_addr
{
    uint32_t baseaddr_di;
    uint32_t baseaddr_do;
    uint32_t baseaddr_ai;
    uint32_t baseaddr_ao;
    uint32_t baseaddr_count;
    uint32_t baseaddr_max;
}modbus_addr_t;

#if 0
#define SPI_DEV0     "/dev/spidev1.0"
#define SPI_DEV1     "/dev/spidev1.1"

#define SPI_SLOT_NUM    3
#define MAX_DATA_NUM    32
#define AIN_CHAN_MAX    8
#define CALIB_MAX       5
#define FILT_NUM        20
#define MAX_CHAN_NUM    16

#define IO_INFO_LEN     4
#define CALIB_USED      0x5a
#define MODBUS_TCP_HEAD_LEN  6

#define CFG_PATH       "/etc/iolib"
#define WRITE_FILE     "/etc/iolib/io_save"
#define IO_CFG_FILE    "/etc/iolib/io_cfg.conf"
#define CALIB_FILE     "/etc/iolib/calibrate"

#if 0
#define ADDR_DO     baseaddr->baseaddr_do
#define ADDR_DI     baseaddr->baseaddr_di
#define ADDR_AI     baseaddr->baseaddr_ai
#define ADDR_AO     baseaddr->baseaddr_ao
#define ADDR_COUNT  baseaddr->baseaddr_count
#define ADDR_MAX    baseaddr->baseaddr_max
#endif

#ifndef bswap_16
#define bswap_16(x)   ((((x) & 0x00FF) << 8) | \
			(((x) & 0xFF00) >> 8))
#endif

#ifndef bswap_32
#define bswap_32(x)   ((((x) & 0x000000FF) << 24) | \
			(((x) & 0x0000FF00) << 8)  | \
			(((x) & 0x00FF0000) >> 8)  | \
			(((x) & 0xFF000000) >> 24))
#endif

enum dev_type
{
    DEV_DO = 1,
    DEV_DI = 2,
    DEV_AO = 3,
    DEV_AI = 4,
    DEV_COUNT = 5,
    DEV_RS485 = 6,
    DEV_RS232_T = 7,
    DEV_RTD = 8,
    DEV_FUNC = 9,
    DEV_DIO = 10,
    DEV_TYPE_MAX
};

enum dev_addr
{
    ADDR_DO = 1000,
    ADDR_DI = 2000,
    ADDR_AI = 3000,
    ADDR_AO = 4000,
    ADDR_COUNT = 5000,
    ADDR_MAX = 9000,
    ADDR_MAP_DO = 10000,
    ADDR_MAP_DI = 20000,
    ADDR_MAP_IR = 30000,
    ADDR_MAP_HR = 40000,
    ADDR_MAP_MAX = 50000,
};

enum spi_cmd_type
{
    SPI_CMD_GET_INFO = 1,
    SPI_CMD_SET_INFO,
    SPI_CMD_GET_CFG,
    SPI_CMD_SET_CFG,
    SPI_CMD_GET_DATA,
    SPI_CMD_SET_DATA,
    SPI_CMD_STATE,
    SPI_CMD_RESET,
    SPI_CMD_CLEAR_COUNT,
    SPI_CMD_MAX,
    SPI_CMD_CALIB_SAVE
};

enum cs_num
{
    SPI_CS_A = 0,
    SPI_CS_B,
    SPI_CS_MAX
};

enum mode_type
{
    AIN_VOL5 = 1,
    AIN_VOL10,
    AIN_mA020,
    AIN_mA420,
    RTD_PT100,
    RTD_PT100_4,
    AIN_VOL1010,
    AIN_VOL55,
    RTD_PT1000_4,
    RTD_PT1000,
    RTD_NI120,
    RTD_RM,
    RTD_VM,
    RTD_TC_J,
    RTD_TC_K,
    RTD_TC_E,
    RTD_TC_T,
    RTD_TC_S,
    RTD_TC_R,
    RTD_TC_B,
    RTD_TC_N,
    RTD_TC_C,
    MODE_TYPE_MAX
};

enum ai_channel_type
{
    MODE_CUR_S = 1, /*4-2-mA,0-20mA*/
    MODE_CUR_D, /*4-2-mA,0-20mA*/
    MODE_VOL_S0, /*0-10V,0-5V*/
    MODE_VOL_D0, /*0-10V,0-5V*/
    MODE_VOL_S1, /*-10-10V,-5-5V*/
    MODE_VOL_D1, /*-10-10V,-5-5V*/
    MODE_MAX
};

enum func_channel_type
{
	HSC_PNP = 1,
	HSC_NPN,
	HSC_DIFF,
	FUNC_SSI,
    HSC_PWM,
	FUNC_MAX
};

enum d1_channel_type
{
	DI_2_PNP = 1,
	DI_2_NPN,
	DI_3_PNP,
	DI_3_NPN,
	DI_MAX
};

enum pt_type
{
    PT_100 = 1,
    PT_1000,
	PT_100_4,
    PT_1000_4,
    PT_NI120,
    PT_RM,
    PT_VM,
    PT_TC,
    PT_MAX
};

typedef int (* modbus_cfg_f)(char *);



typedef struct spi_cfg
{
    int fd;
    int mode;
    int bits;
    int speed;
    int delay;

    int spi_cs;
}spi_cfg_t;

/*
typedef struct mode_info
{
    uint8_t io_type;
    uint8_t io_num;
    uint8_t chan_mode;
    uint8_t hw_ver;
}mode_info_t;
*/

typedef struct calib_cfg {
    float calib_x;
    float calib_y;
    float calib_k;
    float calib_b;
    uint8_t used;
    uint8_t resver[3];
}calib_cfg_t;


typedef struct ain_cfg
{
    int mode;
    int filter;
    float min;
    float max;
    //float ratio;
    float offset;
    int cali_falg;
    int count;
	calib_cfg_t calib[CALIB_MAX + 1];
}aio_cfg_t;

typedef struct hsc_pwm_cfg
{
    uint8_t edge[4];
    uint32_t freq;
    uint8_t phase[4];
}hsc_pwm_cfg_t;

typedef struct tc_cfg
{
    uint8_t mode;
    uint8_t cj_offset;
    uint16_t cj_reg;
}tc_cfg_t;

typedef struct mode_data
{
    uint8_t io_type;
    uint8_t io_num;
    uint8_t chan_mode;
    uint8_t hw_ver;

    uint8_t resverd[3];
    uint8_t online;
    uint8_t written[MAX_DATA_NUM];

    char io_name[16];
    char module[64];

    int slot_id;
    int count;
    int reg_len;
    int need_cfg;
    int cfg_set;
    int float_type;
    int cmd_cfg;
    int read_cfg;

    int count_addr;
    int start_addr;
    int end_addr;
    int start_addr2;
    int end_addr2;

    int eip_in_start;
    int eip_in_end;
    int eip_out_start;
    int eip_out_end;

    int iec104_baseaddr;
    int iec104_addr[MAX_DATA_NUM];
    int change_flag[MAX_DATA_NUM];

    uint8_t io_data[2 * MAX_DATA_NUM];
    uint32_t chan_data[MAX_DATA_NUM];
    uint32_t chan_data_bak[MAX_DATA_NUM];
    uint32_t order_data[MAX_DATA_NUM];

    union
    {
        uint32_t count[MAX_DATA_NUM];
        aio_cfg_t aio[AIN_CHAN_MAX];
        int pw_status[MAX_DATA_NUM];
    }spec;

    hsc_pwm_cfg_t hsc_pwm;
    tc_cfg_t tc_cfg[4];

    int scale;
    int io_status;
    int restart;
    int delay_time;
    float rtd_cur;
    struct timeval last_time;
	//float calib_x[AIN_CHAN_MAX][CALIB_MAX];
	int32_t filter_data[AIN_CHAN_MAX][FILT_NUM];
	uint32_t filter_count[AIN_CHAN_MAX];
    uint32_t filter_start;
}mode_data_t;
#endif

#endif
